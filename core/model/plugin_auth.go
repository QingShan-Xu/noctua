package model

// PluginAuthStatus reports a plugin's non-secret sign-in state for host UI display.
type PluginAuthStatus struct {
	LoggedIn    bool              `json:"logged_in"`
	Account     string            `json:"account,omitempty"`
	Description string            `json:"description,omitempty"`
	Error       string            `json:"error,omitempty"`
	Meta        map[string]string `json:"meta,omitempty"`
}

// PluginAuthOption represents one choice in a select field.
type PluginAuthOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// PluginAuthField describes a single host-rendered native input control.
// Supported Kind values: "text", "password", "textarea", "select", "checkbox", "info".
type PluginAuthField struct {
	Name        string             `json:"name"`
	Label       string             `json:"label"`
	Kind        string             `json:"kind"`
	Placeholder string             `json:"placeholder,omitempty"`
	Value       string             `json:"value,omitempty"`
	Required    bool               `json:"required,omitempty"`
	Options     []PluginAuthOption `json:"options,omitempty"`
	Help        string             `json:"help,omitempty"`
}

// PluginAuthMethod lets a form step present multiple alternative sign-in modes as native tabs
// (for example, password login vs. cookie/token login).
type PluginAuthMethod struct {
	ID          string            `json:"id"`
	Label       string            `json:"label"`
	SubmitLabel string            `json:"submit_label,omitempty"`
	Help        string            `json:"help,omitempty"`
	Fields      []PluginAuthField `json:"fields"`
}

// PluginAuthStep is the host-rendered declarative authentication primitive returned by
// a headless plugin's authStep(stepId, input) or authPoll(pollToken) export.
// Supported Kind values: "form", "qr", "oauth", "done", "error".
type PluginAuthStep struct {
	Kind        string `json:"kind"`
	StepID      string `json:"step_id,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	SubmitLabel string `json:"submit_label,omitempty"`

	// Form fields (Kind == "form")
	Fields    []PluginAuthField  `json:"fields,omitempty"`
	Methods   []PluginAuthMethod `json:"methods,omitempty"`
	ImageData string             `json:"image_data,omitempty"` // optional base64 PNG/JPEG captcha

	// QR / Device Code flow fields (Kind == "qr")
	QRData          string `json:"qr_data,omitempty"`
	QRImageData     string `json:"qr_image_data,omitempty"`
	UserCode        string `json:"user_code,omitempty"`
	VerificationURL string `json:"verification_url,omitempty"`
	PollToken       string `json:"poll_token,omitempty"`
	PollIntervalMs  int    `json:"poll_interval_ms,omitempty"`
	ExpiresInSec    int    `json:"expires_in_sec,omitempty"`

	// System-browser OAuth 2.0 PKCE fields per RFC 8252 (Kind == "oauth")
	AuthURL      string   `json:"auth_url,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
	PKCE         bool     `json:"pkce,omitempty"`
	CallbackPath string   `json:"callback_path,omitempty"`

	// Completion & validation feedback
	Status      *PluginAuthStatus `json:"status,omitempty"`
	Message     string            `json:"message,omitempty"`
	FieldErrors map[string]string `json:"field_errors,omitempty"`
}
