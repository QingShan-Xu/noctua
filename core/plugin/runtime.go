// Package plugin runs isolated Noctua extensions and owns their private files.
package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	"github.com/MoeForge/moejs/node"
	"github.com/MoeForge/moejs/webapi"
	"github.com/heartleo/zlib/core/model"
)

type Options struct {
	MemoryLimit           int64
	Timeout               time.Duration
	Proxy                 string
	VaultKey              []byte
	AllowLoopbackForTests bool
}

type program struct {
	dir      string
	module   *moejs.Module
	importer *moejs.Importer
}

// Cache only immutable code. Both static and dynamic imports resolve inside
// the package, never relative to a host working directory.
func compile(dir, entry string) (*program, error) {
	prog := &program{dir: dir}
	var mu sync.Mutex
	modules := map[string]*moejs.Module{}
	load := func(name string) (*moejs.Module, error) {
		mu.Lock()
		defer mu.Unlock()
		if mod := modules[name]; mod != nil {
			return mod, nil
		}
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			return nil, fs.ErrPermission
		}
		compiler := moejs.Compile
		switch path.Ext(name) {
		case ".ts":
			compiler = moejs.CompileTS
		case ".js", ".mjs":
		default:
			return nil, errors.New("unsupported module extension")
		}
		root, err := os.OpenRoot(prog.dir)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		b, err := root.ReadFile(filepath.FromSlash(name))
		if err != nil {
			return nil, err
		}
		mod, err := compiler(name, string(b))
		if err == nil {
			modules[name] = mod
		}
		return mod, err
	}
	resolve := func(ref moejs.Referrer, spec string) (*moejs.Module, error) {
		if ref == nil || !(strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../")) {
			return nil, fs.ErrPermission
		}
		return load(path.Join(path.Dir(ref.Name()), spec))
	}
	mod, err := load(entry)
	if err != nil {
		return nil, err
	}
	linked, err := moejs.Link(mod, node.Resolver(resolve))
	if err != nil {
		return nil, err
	}
	prog.module = linked
	prog.importer = node.Importer(&moejs.Importer{Resolve: resolve})
	return prog, nil
}

func (m *Manager) invoke(parent context.Context, p *installed, method string, args ...any) (model.PluginCallResult, error) {
	var out model.PluginCallResult
	ctx, cancel := context.WithTimeout(parent, m.opts.Timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return out, err
	}
	hook, err := p.code.module.Hook(method)
	if err != nil {
		return out, err
	}
	rt := moejs.NewRuntime(moejs.Options{MemoryLimit: m.opts.MemoryLimit, DisableDynamicCode: true, Importer: p.code.importer})
	loop, err := eventloop.New(rt, eventloop.Options{})
	if err != nil {
		return out, err
	}
	defer loop.Terminate()
	stop := context.AfterFunc(ctx, func() { loop.Interrupt(ctx.Err()) })
	defer stop()
	manifest := p.info.Manifest
	has := func(perm string) bool { return slices.Contains(manifest.Permissions, perm) }
	opts := node.Options{Buffer: true}
	if has("storage:sandbox") || has("storage:plugin") {
		opts.FS = &node.FSOptions{Root: p.dataDir, Mount: "/data", Cwd: "/data", Write: true, NoDescriptorCache: true}
	}
	files, err := node.InstallLoop(loop, opts)
	if err != nil {
		return out, err
	}
	defer files.Close()
	allow := func(r *http.Request) error {
		if !has("network:http") && !(has("network:https") && r.URL.Scheme == "https") {
			return fs.ErrPermission
		}
		return validateRequest(r)
	}
	web, err := webapi.Install(loop, webapi.Options{Client: m.client, Allow: allow, Context: ctx})
	if err != nil {
		return out, err
	}
	defer web.Close()
	noctuaObj := map[string]any{
		"pluginId": manifest.ID,
		"dataDir":  "/data",
	}
	if has("secrets") && m.secrets != nil {
		pid := manifest.ID
		noctuaObj["secrets"] = map[string]any{
			"get": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				if len(args) < 1 || !args[0].IsString() {
					return moejs.Null(), errors.New("secrets.get requires a string key")
				}
				val, ok, err := m.secrets.Get(pid, args[0].String())
				if err != nil {
					return moejs.Null(), err
				}
				if !ok {
					return moejs.Null(), nil
				}
				return moejs.String(val), nil
			}),
			"set": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				if len(args) < 2 || !args[0].IsString() || !args[1].IsString() {
					return moejs.Undefined(), errors.New("secrets.set requires string key and value")
				}
				return moejs.Undefined(), m.secrets.Set(pid, args[0].String(), args[1].String())
			}),
			"delete": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				if len(args) < 1 || !args[0].IsString() {
					return moejs.Undefined(), errors.New("secrets.delete requires a string key")
				}
				return moejs.Undefined(), m.secrets.Delete(pid, args[0].String())
			}),
			"clear": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
				return moejs.Undefined(), m.secrets.Clear(pid)
			}),
		}
	}
	if err = rt.SetGlobal("noctua", noctuaObj); err != nil {
		return out, err
	}
	var v moejs.Value
	defer rt.AddLiveRoots(func(add func(moejs.Value)) { add(v) })()
	// A promise with no producers must still obey the caller's deadline.
	defer loop.Hold()(nil)
	err = loop.Run(func(rt *moejs.Runtime) error {
		if err := rt.Load(p.code.module); err != nil {
			return err
		}
		values := make([]moejs.Value, len(args))
		for i, arg := range args {
			raw, e := json.Marshal(arg)
			if e != nil {
				return e
			}
			values[i], e = rt.ParseJSON(raw)
			if e != nil {
				return e
			}
		}
		var e error
		v, e = rt.Call(hook, values...)
		if e != nil {
			return e
		}
		state, _, promise := moejs.PromiseResult(v)
		if !promise || state != moejs.PromisePending {
			loop.StopNoWait()
			return nil
		}
		// A stray interval must not keep a completed RPC alive.
		done := rt.Function("settled", 0, func(*moejs.Realm, moejs.Value, []moejs.Value) (moejs.Value, error) {
			loop.StopNoWait()
			return moejs.Undefined(), nil
		})
		then, e := rt.Get(v, "then")
		if e != nil {
			return e
		}
		_, e = rt.CallFunction(then, v, done, done)
		return e
	})
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	if err != nil {
		return out, err
	}
	if state, value, ok := moejs.PromiseResult(v); ok {
		switch state {
		case moejs.PromisePending:
			return out, errors.New("plugin promise pending with no active tasks")
		case moejs.PromiseRejected:
			if msg, e := rt.Get(value, "message"); e == nil && msg.IsString() {
				value = msg
			}
			return out, fmt.Errorf("plugin %s: %s rejected: %s", manifest.ID, method, value.String())
		}
		v = value
	}
	out.Result, err = rt.AppendJSON(nil, v)
	if err != nil {
		return out, err
	}
	if len(out.Result) == 0 {
		out.Result = json.RawMessage("null")
	}
	var meta struct {
		NeedsAuth bool   `json:"needsAuth"`
		Message   string `json:"message"`
	}
	if json.Unmarshal(out.Result, &meta) == nil {
		out.NeedsAuth, out.Message = meta.NeedsAuth, meta.Message
	}
	return out, ctx.Err()
}
