package theme

import "golang.org/x/sys/windows/registry"

// Mode represents the user's theme preference.
type Mode string

const (
	ModeAuto  Mode = "auto"
	ModeDark  Mode = "dark"
	ModeLight Mode = "light"
)

// NextMode cycles theme preference: auto -> dark -> light -> auto.
func NextMode(m Mode) Mode {
	switch m {
	case ModeAuto:
		return ModeDark
	case ModeDark:
		return ModeLight
	default:
		return ModeAuto
	}
}

// Label returns a short UI label for the given mode.
func Label(m Mode) string {
	switch m {
	case ModeDark:
		return "Dark"
	case ModeLight:
		return "Light"
	default:
		return "Auto"
	}
}

// Resolve returns the Palette for the given Mode.
func Resolve(m Mode) Palette {
	switch m {
	case ModeDark:
		return Dark()
	case ModeLight:
		return Light()
	default:
		return Current()
	}
}

// Palette holds Win32 COLORREF (0x00BBGGRR) colors for the popup UI.
type Palette struct {
	IsDark        bool
	Bg            uint32
	Surface       uint32
	SurfaceHover  uint32
	Border        uint32
	TextPrimary   uint32
	TextSecondary uint32
	TextMuted     uint32
	Accent        uint32
	IncreaseBg    uint32
	IncreaseFg    uint32
	DecreaseBg    uint32
	DecreaseFg    uint32
	BarBg         uint32
	BarFill       uint32
	Danger        uint32
}

// RGB converts 8-bit R, G, B values into a Win32 COLORREF (0x00BBGGRR).
func RGB(r, g, b uint8) uint32 {
	return uint32(r) | (uint32(g) << 8) | (uint32(b) << 16)
}

// IsWindowsDark checks HKCU\...\Personalize\AppsUseLightTheme.
func IsWindowsDark() bool {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return true
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return true
	}
	return val == 0
}

// Current returns the active Dark or Light palette matching Windows settings.
func Current() Palette {
	if IsWindowsDark() {
		return Dark()
	}
	return Light()
}

// Dark returns a Windows 11-inspired Dark Slate palette.
func Dark() Palette {
	return Palette{
		IsDark:        true,
		Bg:            RGB(24, 26, 32),
		Surface:       RGB(33, 36, 44),
		SurfaceHover:  RGB(43, 47, 58),
		Border:        RGB(56, 61, 74),
		TextPrimary:   RGB(240, 242, 248),
		TextSecondary: RGB(180, 186, 200),
		TextMuted:     RGB(122, 130, 148),
		Accent:        RGB(96, 165, 250),
		IncreaseBg:    RGB(69, 32, 36),
		IncreaseFg:    RGB(248, 113, 113),
		DecreaseBg:    RGB(22, 58, 46),
		DecreaseFg:    RGB(52, 211, 153),
		BarBg:         RGB(45, 49, 60),
		BarFill:       RGB(59, 130, 246),
		Danger:        RGB(239, 68, 68),
	}
}

// Light returns a clean, high-contrast Light palette.
func Light() Palette {
	return Palette{
		IsDark:        false,
		Bg:            RGB(246, 247, 250),
		Surface:       RGB(255, 255, 255),
		SurfaceHover:  RGB(238, 242, 249),
		Border:        RGB(218, 223, 232),
		TextPrimary:   RGB(24, 28, 36),
		TextSecondary: RGB(78, 86, 102),
		TextMuted:     RGB(130, 138, 154),
		Accent:        RGB(37, 99, 235),
		IncreaseBg:    RGB(254, 226, 226),
		IncreaseFg:    RGB(185, 28, 28),
		DecreaseBg:    RGB(209, 250, 229),
		DecreaseFg:    RGB(4, 120, 87),
		BarBg:         RGB(224, 229, 238),
		BarFill:       RGB(37, 99, 235),
		Danger:        RGB(220, 38, 38),
	}
}
