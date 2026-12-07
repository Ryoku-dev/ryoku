package look

// stockDark and stockLight are Material roles from one harbour-blue seed,
// worn when a render asks for wallpaper colours the machine does not have.
var stockDark = map[string]string{
	"surface": "#101418", "onSurface": "#e0e2e8", "onSurfaceVariant": "#c2c7cf",
	"surfaceContainerLowest": "#0b0f13", "surfaceContainerLow": "#181c20", "surfaceContainer": "#1c2024",
	"surfaceContainerHigh": "#272a2f", "surfaceContainerHighest": "#32353a",
	"outline": "#8c9199", "outlineVariant": "#42474e",
	"primary": "#9ecaff", "onPrimary": "#003258", "primaryContainer": "#00497d", "onPrimaryContainer": "#d1e4ff",
	"secondary": "#bbc7db", "secondaryContainer": "#3b4858", "onSecondaryContainer": "#d7e3f7",
	"tertiary": "#d6bee4", "onTertiary": "#3b2948",
	"error": "#ffb4ab", "onError": "#690005", "scrim": "#000000",
}

var stockLight = map[string]string{
	"surface": "#f8f9ff", "onSurface": "#191c20", "onSurfaceVariant": "#42474e",
	"surfaceContainerLowest": "#ffffff", "surfaceContainerLow": "#f2f3f9", "surfaceContainer": "#eceef4",
	"surfaceContainerHigh": "#e6e8ee", "surfaceContainerHighest": "#e1e2e8",
	"outline": "#73777f", "outlineVariant": "#c2c7cf",
	"primary": "#36618e", "onPrimary": "#ffffff", "primaryContainer": "#d1e4ff", "onPrimaryContainer": "#001d36",
	"secondary": "#535f70", "secondaryContainer": "#d7e3f7", "onSecondaryContainer": "#101c2b",
	"tertiary": "#6b5778", "onTertiary": "#ffffff",
	"error": "#ba1a1a", "onError": "#ffffff", "scrim": "#000000",
}
