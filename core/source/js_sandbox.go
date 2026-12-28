package source

import (
	"context"
	"crypto/md5" // Required by Legado string transforms, never used for authentication.
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
)

var (
	ErrJSTimeout   = errors.New("source: JavaScript timeout")
	ErrJSLimit     = errors.New("source: JavaScript size limit")
	ErrJSExecution = errors.New("source: JavaScript transform failed")
	jsSlots        = make(chan struct{}, 8)
)

// JSSandbox runs string transforms with a fresh global object each time.
// The limits apply to the boundary, not to the entire Go heap.
type JSSandbox struct {
	Timeout        time.Duration
	MaxOutputBytes int
}

const maxJSInput = 2 << 20

func (s JSSandbox) Run(ctx context.Context, script, result, baseURL string) (string, error) {
	if err := context.Cause(ctx); err != nil {
		return "", err
	}
	if len(script) > 32<<10 || len(result) > maxJSInput || len(baseURL) > 16<<10 {
		return "", ErrJSLimit
	}
	if s.Timeout <= 0 {
		s.Timeout = 150 * time.Millisecond
	}
	if s.MaxOutputBytes <= 0 {
		s.MaxOutputBytes = 1 << 20
	}
	ctx, cancel := context.WithTimeoutCause(ctx, s.Timeout, ErrJSTimeout)
	defer cancel()
	select {
	case <-ctx.Done():
		return "", context.Cause(ctx)
	case jsSlots <- struct{}{}:
	}
	vm := goja.New()
	vm.SetParserOptions(parser.WithDisableSourceMaps)
	vm.SetMaxCallStackSize(256)
	type response struct {
		value string
		err   error
	}
	done := make(chan response, 1)
	// Interrupt stops bytecode, but a native operation can delay delivery.
	// Bound outstanding VMs and enforce the caller's deadline independently.
	go func() {
		defer func() {
			<-jsSlots
			if recover() != nil {
				done <- response{err: ErrJSExecution}
			}
		}()
		value, err := s.execute(vm, strings.TrimPrefix(script, "@js:"), result, baseURL)
		done <- response{value, err}
	}()
	select {
	case <-ctx.Done():
		vm.Interrupt(ErrJSTimeout)
		return "", context.Cause(ctx)
	case r := <-done:
		if ctx.Err() != nil {
			return "", context.Cause(ctx)
		}
		return r.value, r.err
	}
}

func (s JSSandbox) execute(vm *goja.Runtime, script, result, base string) (string, error) {
	// Native JS functions avoid exposing reflected Go structs, methods, or
	// errors. Helpers accept only primitive strings, never user-defined coercion.
	java := vm.NewObject()
	helpers := map[string]func(string) string{
		"base64Decode": func(v string) string {
			decoded, err := base64.StdEncoding.DecodeString(v)
			if err != nil {
				panic(vm.NewTypeError("invalid base64"))
			}
			return string(decoded)
		},
		"base64Encode": func(v string) string { return base64.StdEncoding.EncodeToString([]byte(v)) },
		"md5":          func(v string) string { sum := md5.Sum([]byte(v)); return hex.EncodeToString(sum[:]) },
		"encodeURI":    func(v string) string { return strings.ReplaceAll(url.QueryEscape(v), "+", "%20") },
	}
	for name, helper := range helpers {
		if err := java.Set(name, func(call goja.FunctionCall) goja.Value {
			str, ok := call.Argument(0).(goja.String)
			if !ok || str.Length() > maxJSInput {
				panic(vm.NewTypeError("expected bounded string"))
			}
			return vm.ToValue(helper(str.String()))
		}); err != nil {
			return "", ErrJSExecution
		}
	}
	if vm.Set("java", java) != nil || vm.Set("result", result) != nil || vm.Set("baseUrl", base) != nil {
		return "", ErrJSExecution
	}
	// Avoid uninterruptible large allocations from single native calls.
	if _, err := vm.RunString(`
 (function(){
  const apply = Reflect.apply, str = String, num = Number;
  for (const name of ["repeat","padStart","padEnd"]) {
   const original = String.prototype[name];
   String.prototype[name] = function(n, fill) {
    const v = str(this), count = num(n);
    if ((name === "repeat" ? v.length * count : count) > 2097152) throw RangeError();
    return apply(original, v, [count,fill]);
   };
  }
  // Joining a sparse array can allocate a very large string in one
  // native call. Materialize bounded primitive strings in interruptible JS.
  const join = Array.prototype.join;
  Array.prototype.join = function(separator) {
   const n = num(this.length), sep = separator === undefined ? "," : str(separator);
   let size = (n-1)*sep.length;
   if (n > 262144 || size > 2097152) throw RangeError();
   const values = [];
   for (let i=0; i<n; i++) {
    const item = this[i], value = item == null ? "" : str(item);
    size += value.length;
    if (size > 2097152) throw RangeError();
    values[i] = value;
   }
   return apply(join, values, [sep]);
  };
  for(const key of ["ArrayBuffer","DataView","Int8Array","Uint8Array","Uint8ClampedArray",
    "Int16Array","Uint16Array","Int32Array","Uint32Array","Float32Array","Float64Array",
    "BigInt64Array","BigUint64Array","BigInt"]) delete globalThis[key];
 })()`); err != nil {
		return "", ErrJSExecution
	}
	v, err := vm.RunString(script)
	if err != nil {
		return "", ErrJSExecution
	}
	// Do not call user-controlled toString or export cyclic JS object graphs.
	if _, object := v.(*goja.Object); object || goja.IsUndefined(v) || goja.IsNull(v) {
		return "", ErrJSExecution
	}
	if str, ok := v.(goja.String); ok && str.Length() > s.MaxOutputBytes {
		return "", ErrJSLimit
	}
	out := v.String()
	if len(out) > s.MaxOutputBytes {
		return "", ErrJSLimit
	}
	return out, nil
}
