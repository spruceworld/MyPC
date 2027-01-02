package main

// Platform is everything OS-specific the agent does. The Windows version is
// the real one; other systems get a stub so the core can be developed and
// tested anywhere.
type Platform interface {
	Shutdown(delaySec int) error
	Restart(delaySec int) error
	CancelShutdown() error
	Sleep() error
	Hibernate() error
	Lock() error
	SignOut() error
	Volume(action string, level int) error
	Media(key string) error
	OpenApp(app App) error
	OpenURL(url string) error
	Screenshot() ([]byte, error)
	Message(text string) error
	Keys(key string) error
	Clipboard(text string) error
	SetWakeChecks(enabled bool) error
	WakeChecksEnabled() bool
	// KeepAwake asks the OS not to sleep until the returned func is called.
	KeepAwake() func()
	Info() DeviceInfo
}

type Battery struct {
	Percent  int  `json:"percent"`
	Charging bool `json:"charging"`
}

type Memory struct {
	UsedPct int `json:"used_pct"`
	TotalMB int `json:"total_mb"`
}

// DeviceInfo is shown on the dashboard. Keep it small: it is sent every heartbeat.
type DeviceInfo struct {
	OS         string    `json:"os,omitempty"`
	UptimeSec  int64     `json:"uptime_sec,omitempty"`
	Battery    *Battery  `json:"battery"`
	Memory     *Memory   `json:"memory,omitempty"`
	Apps       []AppInfo `json:"apps"`
	WakeChecks bool      `json:"wake_checks"`
	User       string    `json:"user,omitempty"`
	// SignedIn is set by the service build: whether a user is signed in to
	// Windows (commands that need the desktop only work then).
	SignedIn *bool `json:"signed_in,omitempty"`
	// LastCrash is the end of the previous worker's crash output, if any.
	LastCrash string `json:"last_crash,omitempty"`
}

// HostReport is what agent_pair / agent_heartbeat accept as p_info.
type HostReport struct {
	Platform     string     `json:"platform"`
	Hostname     string     `json:"hostname"`
	AgentVersion string     `json:"agent_version"`
	Info         DeviceInfo `json:"info"`
}
