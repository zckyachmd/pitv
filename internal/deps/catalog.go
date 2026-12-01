package deps

func DevelopmentRequirements() []Requirement {
	return []Requirement{
		{Name: "qrencode", Executable: "qrencode", Architecture: "arm64"},
		{Name: "chromium", Executable: "chromium", Optional: true, Architecture: "arm64", Capabilities: []string{"sandbox", "provider-compatibility"}},
		{Name: "labwc", Executable: "labwc", Optional: true, Architecture: "arm64", Capabilities: []string{"kms-seat"}},
		{Name: "pipewire", Executable: "pipewire", Optional: true, Architecture: "arm64", Capabilities: []string{"usable-audio-output"}},
		{Name: "wireplumber", Executable: "wireplumber", Optional: true, Architecture: "arm64", Capabilities: []string{"audio-session"}},
		{Name: "network-manager", Executable: "nmcli", Optional: true, Architecture: "arm64", Capabilities: []string{"safe-host-profile"}},
		{Name: "avahi-daemon", Executable: "avahi-daemon", Optional: true, Architecture: "arm64", Capabilities: []string{"unique-mdns-identity"}},
	}
}
