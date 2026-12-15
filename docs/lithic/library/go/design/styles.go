// Written by go run ./cmd/lithic-tokens from docs/<style>/style.json. Do not edit by hand.
package design

import "time"

// Shadow is a soft shadow: its drop, its blur and its strength.
type Shadow struct{ Drop, Blur, Alpha float32 }

// Spring is a damping ratio and a stiffness at mass 1; a stiffness of 0 means the style has a curve there instead.
type Spring struct{ Damping, Stiffness float32 }

// TypeStyle is one type role as a style sets it.
type TypeStyle struct {
	Family     string
	Weight     int
	Size, Line float32
}

// Alphas is the alpha group of a style file.
type Alphas struct {
	Disabled    float32
	FocusFill   float32
	Hatch       float32
	HoverFill   float32
	HoverInk    float32
	HoverPlane  float32
	OnSel2      float32
	PressFill   float32
	PressPlane  float32
	PressRow    float32
	ScrimDark   float32
	ScrimLight  float32
	SelMix      float32
	WorkingBase float32
}

// Corners is the corner group of a style file.
type Corners struct {
	Badge           float32
	Button          float32
	ButtonPress     float32
	Card            float32
	Chip            float32
	ChipOn          float32
	ChipPress       float32
	Dialog          float32
	Drawer          float32
	Fab             float32
	FabPress        float32
	Field           float32
	FieldPress      float32
	IconButton      float32
	IconButtonPress float32
	Key             float32
	Menu            float32
	MenuItem        float32
	MenuItemEdge    float32
	Nav             float32
	Pane            float32
	Progress        float32
	RailItem        float32
	Row             float32
	RowHover        float32
	RowInner        float32
	Search          float32
	Segment         float32
	SegmentOn       float32
	SegmentPress    float32
	SegmentTrack    float32
	Slider          float32
	Snackbar        float32
	SplitInner      float32
	SplitInnerPress float32
	Swatch          float32
	SwitchKnob      float32
	SwitchTrack     float32
	Tab             float32
	TabMark         float32
	Thumb           float32
	Tile            float32
	Toolbar         float32
	Tooltip         float32
}

// Looks is the look group of a style file.
type Looks struct {
	Badge        string
	Changed      string
	Disabled     string
	Engraved     bool
	FillShift    string
	Icons        string
	Layer        bool
	Mark         string
	Open         string
	Progress     string
	Ripple       bool
	Rows         string
	Segments     string
	Slider       string
	SnackbarLife bool
	Swatch       string
	TabMark      string
	Working      string
}

// Motions is the motion group of a style file.
type Motions struct {
	BladeFlex     time.Duration
	CountUp       time.Duration
	Curve         [4]float32
	CurveClose    [4]float32
	CurveMark     [4]float32
	CurveMorph    [4]float32
	CurveMove     [4]float32
	CurveOpen     [4]float32
	CurveTint     [4]float32
	DialogIn      time.Duration
	DialogOut     time.Duration
	DrawerIn      time.Duration
	DrawerOut     time.Duration
	DropdownIn    time.Duration
	DropdownOut   time.Duration
	Effects       time.Duration
	EffectsFast   time.Duration
	EffectsSlow   time.Duration
	Field         time.Duration
	FocusIn       time.Duration
	FocusOut      time.Duration
	Glide         time.Duration
	GlideMax      time.Duration
	Highlight     time.Duration
	HoverIn       time.Duration
	HoverOut      time.Duration
	MenuIn        time.Duration
	MenuOut       time.Duration
	Morph         time.Duration
	Navigate      time.Duration
	Notch         time.Duration
	PlacardIn     time.Duration
	PlacardLife   time.Duration
	PlacardOut    time.Duration
	Press         time.Duration
	Reveal        time.Duration
	RevealStagger time.Duration
	RippleFade    time.Duration
	RippleGrow    time.Duration
	Seal          time.Duration
	Select        time.Duration
	Spatial       time.Duration
	SpatialFast   time.Duration
	SpatialSlow   time.Duration
	Sweep         time.Duration
	SwitchMove    time.Duration
	TooltipDelay  time.Duration
	TooltipIn     time.Duration
	Unfold        time.Duration
	WakeFollow    time.Duration
	WakeSettle    time.Duration
	Wheel         time.Duration
	Working       time.Duration
}

// Paints is the paint group of a style file.
type Paints struct {
	Badge            string
	BadgeInk         string
	ButtonLine       string
	ButtonLineInk    string
	ButtonLineStroke string
	ButtonQuietInk   string
	ButtonTonal      string
	ButtonTonalInk   string
	Card             string
	CardStroke       string
	Chip             string
	ChipInk          string
	ChipOn           string
	ChipOnInk        string
	ChipStroke       string
	Dialog           string
	DialogStroke     string
	DialogText       string
	DialogTitle      string
	Field            string
	FieldFocus       string
	FieldLabel       string
	FieldLabelFocus  string
	FieldLine        string
	FieldStroke      string
	Focus            string
	FocusInner       string
	IconInk          string
	Key              string
	KeyStroke        string
	ListPane         string
	Menu             string
	MenuOn           string
	MenuOnInk        string
	MenuStroke       string
	Nav              string
	NavInk           string
	NavOn            string
	NavOnInk         string
	Pane             string
	PaneStroke       string
	Progress         string
	ProgressRest     string
	ProgressStop     string
	RailOn           string
	RailOnInk        string
	RailOnLabel      string
	Row              string
	RowInk           string
	RowLine          string
	RowOn            string
	RowOnInk         string
	RowPlane         string
	Scrim            string
	Search           string
	SearchStroke     string
	Section          string
	Segment          string
	SegmentInk       string
	SegmentOn        string
	SegmentOnInk     string
	SegmentStroke    string
	SegmentTrack     string
	Side             string
	SliderFill       string
	SliderHandle     string
	SliderKnob       string
	SliderRest       string
	SliderStop       string
	Snackbar         string
	SnackbarAction   string
	SnackbarInk      string
	SnackbarStroke   string
	SwatchRing       string
	SwitchHalo       string
	SwitchOff        string
	SwitchOffKnob    string
	SwitchOffKnobHot string
	SwitchOffStroke  string
	SwitchOn         string
	SwitchOnKnob     string
	SwitchOnKnobHot  string
	TabInk           string
	TabLine          string
	TabMark          string
	TabOnInk         string
	Thumb            string
	ThumbActive      string
	Tooltip          string
	TooltipInk       string
	TooltipStroke    string
}

// Shadows is the shadow group of a style file.
type Shadows struct {
	Card     Shadow
	Dialog   Shadow
	Menu     Shadow
	Snackbar Shadow
	Tooltip  Shadow
}

// Sizes is the size group of a style file.
type Sizes struct {
	BadgeDot                   float32
	BladeIndeterminateFraction float32
	BladeMarker                float32
	BladeMeterAlertAt          float32
	BladeTrack                 float32
	BoardColumnsAt             float32
	BoardMax                   float32
	BrandCutRatio              float32
	BrandMark                  float32
	BrandMarkCompact           float32
	BrandOctagonApothemRatio   float32
	BrandOutline               float32
	BrandPointRatio            float32
	BrandPointerFarRatio       float32
	BrandPointerMidRatio       float32
	BrandPointerNearRatio      float32
	CardInset                  float32
	CatalogueDialogWidth       float32
	CatalogueGridGap           float32
	CatalogueTileHeight        float32
	CatalogueTileWidthMax      float32
	CatalogueTileWidthMin      float32
	ChartBaseline              float32
	ChartHatchGap              float32
	ChartHatchLine             float32
	ChartLine                  float32
	ChartTick                  float32
	ControlPressCutGrow        float32
	ControlPressSink           float32
	DesignPreviewRatio         float32
	DialogActionGap            float32
	DialogActionsGap           float32
	DialogConfirmFieldGap      float32
	DialogEnterTravel          float32
	DialogExitTravel           float32
	DialogMargin               float32
	DialogPadding              float32
	DialogScaleRatio           float32
	DialogTitleGap             float32
	DialogWidth                float32
	DraftAsideBelow            float32
	DraftAsideFraction         float32
	DraftAsideMax              float32
	DraftAsideMin              float32
	DraftFormMax               float32
	DraftWideAt                float32
	DrawerCrest                float32
	DropdownCrest              float32
	EmptyBodyMax               float32
	EmptyFrame                 float32
	EmptyIcon                  float32
	FactsLabelWidth            float32
	FactsRowHeight             float32
	FilterCheck                float32
	FilterCountGap             float32
	FilterGap                  float32
	FilterHeight               float32
	FilterInset                float32
	FilterStroke               float32
	FlakeHeightRatio           float32
	FlakeNominal               float32
	FlakeOutline               float32
	FlakeWidthRatio            float32
	FocusCutGrow               float32
	FocusRingGap               float32
	FocusRingWidth             float32
	GroupHeaderBottom          float32
	GroupHeaderLeft            float32
	GroupHeaderRight           float32
	GroupHeaderTop             float32
	Hairline                   float32
	HeaderActionsGap           float32
	HeaderBottom               float32
	HeaderContentGap           float32
	HeaderMark                 float32
	HeaderMarkGap              float32
	HeaderMarksGap             float32
	HeaderNameCompactAt        float32
	HeaderNoteGap              float32
	HeaderProofGap             float32
	HeaderSide                 float32
	HeaderTop                  float32
	IconPlaque                 float32
	IconPlaqueIcon             float32
	IconPlaqueIconSmall        float32
	IconPlaqueSmall            float32
	LiquidBow                  float32
	LiquidInset                float32
	ListExpanded               float32
	ListInset                  float32
	ListMedium                 float32
	MenuDividerInset           float32
	MenuIcon                   float32
	MenuIconGap                float32
	MenuInset                  float32
	MenuItem                   float32
	MenuItemGap                float32
	MenuItemInset              float32
	MenuPaddingVertical        float32
	MenuShortcutGap            float32
	MenuVisibleItemsCount      float32
	MenuWidthMax               float32
	MenuWidthMin               float32
	MorphBow                   float32
	NavBar                     float32
	NavGap                     float32
	NavHeight                  float32
	NavIcon                    float32
	NavInset                   float32
	NewPlaqueHeight            float32
	NewPlaqueHeightCompact     float32
	NewPlaqueIcon              float32
	NewPlaqueIconCompact       float32
	NewPlaqueLabelGap          float32
	NewPlaqueWidth             float32
	NewPlaqueWidthCompact      float32
	OpenScaleRatio             float32
	PaneBodyGap                float32
	PaneDecorStrip             float32
	PaneGap                    float32
	PaneRightWeb               float32
	PaneTop                    float32
	PickerArrow                float32
	PickerArrowGap             float32
	PickerHeight               float32
	PickerHeightRow            float32
	PickerInset                float32
	PickerWidthMin             float32
	PinnedTileMinHeight        float32
	PlacardActionHeight        float32
	PlacardActionInset         float32
	PlacardBlade               float32
	PlacardBottom              float32
	PlacardHeight              float32
	PlacardInset               float32
	PlacardOvershoot           float32
	PlacardRise                float32
	PlacardStackCount          float32
	PlacardStackGap            float32
	PlacardSwellRatio          float32
	PlacardTrailingInset       float32
	PlacardWidthMax            float32
	PlaqueGap                  float32
	PlaqueGapSmall             float32
	PlaqueHeight               float32
	PlaqueHeightSmall          float32
	PlaqueIcon                 float32
	PlaqueIconSmall            float32
	PlaqueInset                float32
	PlaqueInsetSmall           float32
	PlaqueWidthMin             float32
	PopoverAnchorGap           float32
	PopoverEnterTravel         float32
	PopoverExitTravel          float32
	ProgressGap                float32
	ProgressStop               float32
	RailBottomColumns          float32
	RailBottomHeight           float32
	RailDestinationCompact     float32
	RailDestinationExpanded    float32
	RailDestinationIcon        float32
	RailDestinationMedium      float32
	RailExpanded               float32
	RailHomeExpanded           float32
	RailHomeMedium             float32
	RailHomeTop                float32
	RailItemBottomInset        float32
	RailItemLabelGap           float32
	RailMarkHeight             float32
	RailMarkWidth              float32
	RailMedium                 float32
	RailNewYExpanded           float32
	RailNewYMedium             float32
	RailStartExpanded          float32
	RailStartMedium            float32
	RailTileGap                float32
	RowControlGap              float32
	RowDivider                 float32
	RowHeight                  float32
	RowHeightTall              float32
	RowInset                   float32
	RowListGap                 float32
	RowListWheelNotch          float32
	RowPadding                 float32
	ScrollThumb                float32
	ScrollThumbInset           float32
	ScrollThumbMin             float32
	SearchClear                float32
	SearchClearInset           float32
	SearchHeight               float32
	SearchIcon                 float32
	SearchIconInset            float32
	SearchLeading              float32
	SearchWidth                float32
	SectionIndexGap            float32
	SectionIndexInset          float32
	SectionIndexRow            float32
	SectionIndexRowGap         float32
	SectionIndexWidth          float32
	SectionInset               float32
	SegmentGap                 float32
	SegmentHeight              float32
	SegmentHeightRow           float32
	SegmentInset               float32
	SegmentLabelInset          float32
	SettingsChoiceMin          float32
	SettingsControlMax         float32
	SettingsDetailGap          float32
	SettingsExpandedMax        float32
	SettingsFieldMax           float32
	SettingsInsetSide          float32
	SettingsInsetVertical      float32
	SettingsMediumMax          float32
	SettingsRowGap             float32
	SettingsTextMeasureMax     float32
	SkeletonBarGap             float32
	SkeletonBarHeight          float32
	SkeletonBarLongFraction    float32
	SkeletonBarShortFraction   float32
	SkeletonInset              float32
	SlabBelow                  float32
	SlabInset                  float32
	SlabTitleGap               float32
	SliderGap                  float32
	SliderHandleHeight         float32
	SliderHandlePress          float32
	SliderHandleWidth          float32
	SliderHeight               float32
	SliderInnerCorner          float32
	SliderKeyboardStep         float32
	SliderKnobInner            float32
	SliderStop                 float32
	SliderTrack                float32
	SliderWidth                float32
	SplitPlaqueGap             float32
	SplitPlaqueMoreWidth       float32
	StepperGap                 float32
	StepperUnitGap             float32
	Swatch                     float32
	TabletHeight               float32
	TabletHeightCompact        float32
	TabletInsetLeft            float32
	TabletInsetRight           float32
	TabletMark                 float32
	TabletMarkGap              float32
	TabletProgress             float32
	TabletTrailingMin          float32
	TabsBaseline               float32
	TabsBlade                  float32
	TabsHeight                 float32
	TabsLabelExtra             float32
	TabsMaxCount               float32
	TextFieldDefaultWidth      float32
	TextFieldHeight            float32
	TextFieldHeightRow         float32
	TextFieldHelpGap           float32
	TextFieldHelpInset         float32
	TextFieldInset             float32
	TextFieldInsetRow          float32
	TextFieldLabelGap          float32
	TextFieldLine              float32
	TextFieldLineFocus         float32
	TextFieldSecretAction      float32
	TextFieldSecretInset       float32
	TextFieldStroke            float32
	TextFieldStrokeFocus       float32
	ToggleCheck                float32
	ToggleHalo                 float32
	ToggleHeight               float32
	ToggleInset                float32
	ToggleKnob                 float32
	ToggleKnobOn               float32
	ToggleKnobPress            float32
	ToggleLabelGap             float32
	ToggleStroke               float32
	ToggleWidth                float32
	TooltipAnchorGap           float32
	TooltipPaddingHorizontal   float32
	TooltipPaddingVertical     float32
	TooltipTravel              float32
	TooltipWidthMax            float32
	WakeReach                  float32
	WakeSwell                  float32
	WindowDefaultHeight        float32
	WindowDefaultWidth         float32
	WindowMinHeight            float32
	WindowMinWidth             float32
	WorkContentInset           float32
	WorkPaneRise               float32
	WorkingFlakeCount          float32
	WorkingFlakeGapRatio       float32
	WorkingFlakeHeightRatio    float32
	WorkingFlakeWidthRatio     float32
	WorkingStroke              float32
}

// Springs is the spring group of a style file.
type Springs struct {
	Mark Spring
	Move Spring
}

// Types is the type group of a style file.
type Types struct {
	Body     TypeStyle
	Caption  TypeStyle
	Detail   TypeStyle
	Group    TypeStyle
	Label    TypeStyle
	Mono     TypeStyle
	MonoSm   TypeStyle
	Name     TypeStyle
	Proof    TypeStyle
	Row      TypeStyle
	Section  TypeStyle
	Sentence TypeStyle
	Title    TypeStyle
}

// Spec is everything a style file says.
type Spec struct {
	Round, Desktop bool
	Steps          [][2]float32
	Alpha          Alphas
	Corner         Corners
	Look           Looks
	Motion         Motions
	Paint          Paints
	Shadow         Shadows
	Size           Sizes
	Spring         Springs
	Type           Types
}

var specs = [...]Spec{
	Lithic: {
		Round:   false,
		Desktop: false,
		Steps:   [][2]float32{},
		Alpha: Alphas{
			Disabled:    0.5,
			FocusFill:   0,
			Hatch:       0.3,
			HoverFill:   0.1,
			HoverInk:    0.1,
			HoverPlane:  0.06,
			OnSel2:      0.2,
			PressFill:   0,
			PressPlane:  0.06,
			PressRow:    0.08,
			ScrimDark:   0.62,
			ScrimLight:  0.45,
			SelMix:      0.5,
			WorkingBase: 0.55,
		},
		Corner: Corners{
			Badge:           3,
			Button:          8,
			ButtonPress:     12,
			Card:            8,
			Chip:            8,
			ChipOn:          8,
			ChipPress:       12,
			Dialog:          8,
			Drawer:          8,
			Fab:             8,
			FabPress:        12,
			Field:           8,
			FieldPress:      12,
			IconButton:      8,
			IconButtonPress: 12,
			Key:             3,
			Menu:            8,
			MenuItem:        8,
			MenuItemEdge:    8,
			Nav:             8,
			Pane:            8,
			Progress:        3,
			RailItem:        8,
			Row:             8,
			RowHover:        8,
			RowInner:        8,
			Search:          8,
			Segment:         5,
			SegmentOn:       5,
			SegmentPress:    9,
			SegmentTrack:    8,
			Slider:          8,
			Snackbar:        8,
			SplitInner:      0,
			SplitInnerPress: 0,
			Swatch:          3,
			SwitchKnob:      2,
			SwitchTrack:     4,
			Tab:             3,
			TabMark:         3,
			Thumb:           3,
			Tile:            8,
			Toolbar:         8,
			Tooltip:         4,
		},
		Look: Looks{
			Badge:        "notch",
			Changed:      "word",
			Disabled:     "fade",
			Engraved:     true,
			FillShift:    "ink",
			Icons:        "Material Symbols Sharp",
			Layer:        false,
			Mark:         "liquid",
			Open:         "unfold",
			Progress:     "blade",
			Ripple:       false,
			Rows:         "ruled",
			Segments:     "track",
			Slider:       "wake",
			SnackbarLife: true,
			Swatch:       "hatch",
			TabMark:      "tab",
			Working:      "seal",
		},
		Motion: Motions{
			BladeFlex:     280 * time.Millisecond,
			CountUp:       640 * time.Millisecond,
			Curve:         [4]float32{0.2, 0, 0, 1},
			CurveClose:    [4]float32{0.55, 0.02, 0.72, 0.55},
			CurveMark:     [4]float32{0.2, 0, 0, 1},
			CurveMorph:    [4]float32{0.28, 0.11, 0.22, 1},
			CurveMove:     [4]float32{0.2, 0, 0, 1},
			CurveOpen:     [4]float32{0.23, 0.72, 0.28, 1},
			CurveTint:     [4]float32{0.2, 0, 0, 1},
			DialogIn:      300 * time.Millisecond,
			DialogOut:     160 * time.Millisecond,
			DrawerIn:      540 * time.Millisecond,
			DrawerOut:     480 * time.Millisecond,
			DropdownIn:    440 * time.Millisecond,
			DropdownOut:   380 * time.Millisecond,
			Effects:       160 * time.Millisecond,
			EffectsFast:   120 * time.Millisecond,
			EffectsSlow:   320 * time.Millisecond,
			Field:         320 * time.Millisecond,
			FocusIn:       120 * time.Millisecond,
			FocusOut:      100 * time.Millisecond,
			Glide:         320 * time.Millisecond,
			GlideMax:      420 * time.Millisecond,
			Highlight:     1600 * time.Millisecond,
			HoverIn:       160 * time.Millisecond,
			HoverOut:      100 * time.Millisecond,
			MenuIn:        160 * time.Millisecond,
			MenuOut:       100 * time.Millisecond,
			Morph:         560 * time.Millisecond,
			Navigate:      200 * time.Millisecond,
			Notch:         200 * time.Millisecond,
			PlacardIn:     300 * time.Millisecond,
			PlacardLife:   5000 * time.Millisecond,
			PlacardOut:    220 * time.Millisecond,
			Press:         90 * time.Millisecond,
			Reveal:        200 * time.Millisecond,
			RevealStagger: 40 * time.Millisecond,
			RippleFade:    0 * time.Millisecond,
			RippleGrow:    0 * time.Millisecond,
			Seal:          1480 * time.Millisecond,
			Select:        240 * time.Millisecond,
			Spatial:       320 * time.Millisecond,
			SpatialFast:   240 * time.Millisecond,
			SpatialSlow:   540 * time.Millisecond,
			Sweep:         1280 * time.Millisecond,
			SwitchMove:    240 * time.Millisecond,
			TooltipDelay:  600 * time.Millisecond,
			TooltipIn:     300 * time.Millisecond,
			Unfold:        200 * time.Millisecond,
			WakeFollow:    75 * time.Millisecond,
			WakeSettle:    155 * time.Millisecond,
			Wheel:         140 * time.Millisecond,
			Working:       900 * time.Millisecond,
		},
		Paint: Paints{
			Badge:            "amber",
			BadgeInk:         "ground",
			ButtonLine:       "none",
			ButtonLineInk:    "goldInk",
			ButtonLineStroke: "goldInk",
			ButtonQuietInk:   "fg2",
			ButtonTonal:      "field",
			ButtonTonalInk:   "fg",
			Card:             "slab",
			CardStroke:       "vein",
			Chip:             "none",
			ChipInk:          "fg2",
			ChipOn:           "sel",
			ChipOnInk:        "onSel",
			ChipStroke:       "none",
			Dialog:           "stone4",
			DialogStroke:     "vein",
			DialogText:       "fg2",
			DialogTitle:      "fg",
			Field:            "field",
			FieldFocus:       "fg2",
			FieldLabel:       "fg2",
			FieldLabelFocus:  "fg2",
			FieldLine:        "none",
			FieldStroke:      "edge",
			Focus:            "fg2",
			FocusInner:       "none",
			IconInk:          "fg2",
			Key:              "field",
			KeyStroke:        "edge",
			ListPane:         "stone1",
			Menu:             "stone4",
			MenuOn:           "container",
			MenuOnInk:        "containerInk",
			MenuStroke:       "vein",
			Nav:              "none",
			NavInk:           "fg2",
			NavOn:            "sel",
			NavOnInk:         "onSel",
			Pane:             "stone2",
			PaneStroke:       "vein",
			Progress:         "sel",
			ProgressRest:     "field",
			ProgressStop:     "none",
			RailOn:           "sel",
			RailOnInk:        "onSel",
			RailOnLabel:      "onSel",
			Row:              "none",
			RowInk:           "fg",
			RowLine:          "vein",
			RowOn:            "sel",
			RowOnInk:         "onSel",
			RowPlane:         "none",
			Scrim:            "scrim",
			Search:           "field",
			SearchStroke:     "edge",
			Section:          "fg",
			Segment:          "none",
			SegmentInk:       "fg2",
			SegmentOn:        "sel",
			SegmentOnInk:     "onSel",
			SegmentStroke:    "vein",
			SegmentTrack:     "field",
			Side:             "ground",
			SliderFill:       "sel",
			SliderHandle:     "sel",
			SliderKnob:       "none",
			SliderRest:       "field",
			SliderStop:       "none",
			Snackbar:         "sel",
			SnackbarAction:   "onSel",
			SnackbarInk:      "onSel",
			SnackbarStroke:   "vein",
			SwatchRing:       "sel",
			SwitchHalo:       "none",
			SwitchOff:        "stone4",
			SwitchOffKnob:    "fg2",
			SwitchOffKnobHot: "fg2",
			SwitchOffStroke:  "vein",
			SwitchOn:         "sel",
			SwitchOnKnob:     "onSel",
			SwitchOnKnobHot:  "onSel",
			TabInk:           "fg3",
			TabLine:          "vein",
			TabMark:          "fg",
			TabOnInk:         "fg",
			Thumb:            "edge",
			ThumbActive:      "fg3",
			Tooltip:          "stone4",
			TooltipInk:       "fg",
			TooltipStroke:    "vein",
		},
		Shadow: Shadows{
			Card:     Shadow{0, 0, 0},
			Dialog:   Shadow{0, 0, 0},
			Menu:     Shadow{0, 0, 0},
			Snackbar: Shadow{0, 0, 0},
			Tooltip:  Shadow{0, 0, 0},
		},
		Size: Sizes{
			BadgeDot:                   6,
			BladeIndeterminateFraction: 0.25,
			BladeMarker:                2,
			BladeMeterAlertAt:          0.9,
			BladeTrack:                 6,
			BoardColumnsAt:             860,
			BoardMax:                   1240,
			BrandCutRatio:              0.22,
			BrandMark:                  40,
			BrandMarkCompact:           21,
			BrandOctagonApothemRatio:   0.28,
			BrandOutline:               1.5,
			BrandPointRatio:            0.045,
			BrandPointerFarRatio:       0.31,
			BrandPointerMidRatio:       0.14,
			BrandPointerNearRatio:      0.06,
			CardInset:                  21,
			CatalogueDialogWidth:       720,
			CatalogueGridGap:           4,
			CatalogueTileHeight:        128,
			CatalogueTileWidthMax:      260,
			CatalogueTileWidthMin:      200,
			ChartBaseline:              1,
			ChartHatchGap:              6,
			ChartHatchLine:             1,
			ChartLine:                  1.5,
			ChartTick:                  4,
			ControlPressCutGrow:        4,
			ControlPressSink:           1,
			DesignPreviewRatio:         1.6,
			DialogActionGap:            8,
			DialogActionsGap:           34,
			DialogConfirmFieldGap:      21,
			DialogEnterTravel:          12,
			DialogExitTravel:           8,
			DialogMargin:               16,
			DialogPadding:              34,
			DialogScaleRatio:           1,
			DialogTitleGap:             21,
			DialogWidth:                520,
			DraftAsideBelow:            600,
			DraftAsideFraction:         0.36,
			DraftAsideMax:              400,
			DraftAsideMin:              300,
			DraftFormMax:               600,
			DraftWideAt:                820,
			DrawerCrest:                60,
			DropdownCrest:              29,
			EmptyBodyMax:               420,
			EmptyFrame:                 72,
			EmptyIcon:                  30,
			FactsLabelWidth:            140,
			FactsRowHeight:             44,
			FilterCheck:                0,
			FilterCountGap:             6,
			FilterGap:                  4,
			FilterHeight:               32,
			FilterInset:                13,
			FilterStroke:               0,
			FlakeHeightRatio:           0.7,
			FlakeNominal:               9,
			FlakeOutline:               1.5,
			FlakeWidthRatio:            1.4,
			FocusCutGrow:               2,
			FocusRingGap:               2,
			FocusRingWidth:             2,
			GroupHeaderBottom:          6,
			GroupHeaderLeft:            6,
			GroupHeaderRight:           4,
			GroupHeaderTop:             14,
			Hairline:                   1,
			HeaderActionsGap:           21,
			HeaderBottom:               26,
			HeaderContentGap:           21,
			HeaderMark:                 44,
			HeaderMarkGap:              13,
			HeaderMarksGap:             4,
			HeaderNameCompactAt:        640,
			HeaderNoteGap:              4,
			HeaderProofGap:             8,
			HeaderSide:                 36,
			HeaderTop:                  30,
			IconPlaque:                 40,
			IconPlaqueIcon:             20,
			IconPlaqueIconSmall:        18,
			IconPlaqueSmall:            32,
			LiquidBow:                  2,
			LiquidInset:                10,
			ListExpanded:               384,
			ListInset:                  10,
			ListMedium:                 320,
			MenuDividerInset:           8,
			MenuIcon:                   20,
			MenuIconGap:                12,
			MenuInset:                  16,
			MenuItem:                   40,
			MenuItemGap:                0,
			MenuItemInset:              4,
			MenuPaddingVertical:        6,
			MenuShortcutGap:            13,
			MenuVisibleItemsCount:      10.5,
			MenuWidthMax:               360,
			MenuWidthMin:               220,
			MorphBow:                   19,
			NavBar:                     0,
			NavGap:                     12,
			NavHeight:                  40,
			NavIcon:                    20,
			NavInset:                   12,
			NewPlaqueHeight:            52,
			NewPlaqueHeightCompact:     40,
			NewPlaqueIcon:              21,
			NewPlaqueIconCompact:       20,
			NewPlaqueLabelGap:          2,
			NewPlaqueWidth:             62,
			NewPlaqueWidthCompact:      48,
			OpenScaleRatio:             1,
			PaneBodyGap:                8,
			PaneDecorStrip:             32,
			PaneGap:                    8,
			PaneRightWeb:               10,
			PaneTop:                    10,
			PickerArrow:                20,
			PickerArrowGap:             10,
			PickerHeight:               44,
			PickerHeightRow:            44,
			PickerInset:                14,
			PickerWidthMin:             160,
			PinnedTileMinHeight:        154,
			PlacardActionHeight:        32,
			PlacardActionInset:         13,
			PlacardBlade:               2,
			PlacardBottom:              24,
			PlacardHeight:              48,
			PlacardInset:               16,
			PlacardOvershoot:           2,
			PlacardRise:                8,
			PlacardStackCount:          3,
			PlacardStackGap:            8,
			PlacardSwellRatio:          0.26,
			PlacardTrailingInset:       8,
			PlacardWidthMax:            560,
			PlaqueGap:                  8,
			PlaqueGapSmall:             6,
			PlaqueHeight:               40,
			PlaqueHeightSmall:          32,
			PlaqueIcon:                 19,
			PlaqueIconSmall:            17,
			PlaqueInset:                18,
			PlaqueInsetSmall:           13,
			PlaqueWidthMin:             0,
			PopoverAnchorGap:           8,
			PopoverEnterTravel:         6,
			PopoverExitTravel:          4,
			ProgressGap:                0,
			ProgressStop:               0,
			RailBottomColumns:          5,
			RailBottomHeight:           64,
			RailDestinationCompact:     48,
			RailDestinationExpanded:    64,
			RailDestinationIcon:        21,
			RailDestinationMedium:      56,
			RailExpanded:               88,
			RailHomeExpanded:           56,
			RailHomeMedium:             48,
			RailHomeTop:                16,
			RailItemBottomInset:        16,
			RailItemLabelGap:           5,
			RailMarkHeight:             0,
			RailMarkWidth:              0,
			RailMedium:                 72,
			RailNewYExpanded:           168,
			RailNewYMedium:             152,
			RailStartExpanded:          96,
			RailStartMedium:            88,
			RailTileGap:                8,
			RowControlGap:              21,
			RowDivider:                 1,
			RowHeight:                  44,
			RowHeightTall:              44,
			RowInset:                   8,
			RowListGap:                 4,
			RowListWheelNotch:          120,
			RowPadding:                 4,
			ScrollThumb:                3,
			ScrollThumbInset:           0,
			ScrollThumbMin:             12,
			SearchClear:                32,
			SearchClearInset:           6,
			SearchHeight:               44,
			SearchIcon:                 20,
			SearchIconInset:            14,
			SearchLeading:              42,
			SearchWidth:                280,
			SectionIndexGap:            34,
			SectionIndexInset:          13,
			SectionIndexRow:            48,
			SectionIndexRowGap:         4,
			SectionIndexWidth:          200,
			SectionInset:               0,
			SegmentGap:                 0,
			SegmentHeight:              36,
			SegmentHeightRow:           36,
			SegmentInset:               4,
			SegmentLabelInset:          21,
			SettingsChoiceMin:          240,
			SettingsControlMax:         320,
			SettingsDetailGap:          2,
			SettingsExpandedMax:        994,
			SettingsFieldMax:           420,
			SettingsInsetSide:          36,
			SettingsInsetVertical:      34,
			SettingsMediumMax:          760,
			SettingsRowGap:             13,
			SettingsTextMeasureMax:     720,
			SkeletonBarGap:             8,
			SkeletonBarHeight:          8,
			SkeletonBarLongFraction:    0.6,
			SkeletonBarShortFraction:   0.35,
			SkeletonInset:              16,
			SlabBelow:                  21,
			SlabInset:                  21,
			SlabTitleGap:               13,
			SliderGap:                  0,
			SliderHandleHeight:         20,
			SliderHandlePress:          8,
			SliderHandleWidth:          8,
			SliderHeight:               32,
			SliderInnerCorner:          0,
			SliderKeyboardStep:         0.05,
			SliderKnobInner:            0,
			SliderStop:                 0,
			SliderTrack:                6,
			SliderWidth:                160,
			SplitPlaqueGap:             2,
			SplitPlaqueMoreWidth:       40,
			StepperGap:                 8,
			StepperUnitGap:             4,
			Swatch:                     44,
			TabletHeight:               56,
			TabletHeightCompact:        48,
			TabletInsetLeft:            16,
			TabletInsetRight:           12,
			TabletMark:                 32,
			TabletMarkGap:              13,
			TabletProgress:             2,
			TabletTrailingMin:          72,
			TabsBaseline:               1,
			TabsBlade:                  3,
			TabsHeight:                 44,
			TabsLabelExtra:             24,
			TabsMaxCount:               5,
			TextFieldDefaultWidth:      240,
			TextFieldHeight:            44,
			TextFieldHeightRow:         44,
			TextFieldHelpGap:           4,
			TextFieldHelpInset:         0,
			TextFieldInset:             14,
			TextFieldInsetRow:          14,
			TextFieldLabelGap:          4,
			TextFieldLine:              0,
			TextFieldLineFocus:         0,
			TextFieldSecretAction:      32,
			TextFieldSecretInset:       6,
			TextFieldStroke:            1,
			TextFieldStrokeFocus:       1,
			ToggleCheck:                0,
			ToggleHalo:                 0,
			ToggleHeight:               22,
			ToggleInset:                4,
			ToggleKnob:                 14,
			ToggleKnobOn:               14,
			ToggleKnobPress:            14,
			ToggleLabelGap:             8,
			ToggleStroke:               1,
			ToggleWidth:                40,
			TooltipAnchorGap:           8,
			TooltipPaddingHorizontal:   8,
			TooltipPaddingVertical:     6,
			TooltipTravel:              8,
			TooltipWidthMax:            320,
			WakeReach:                  120,
			WakeSwell:                  7,
			WindowDefaultHeight:        800,
			WindowDefaultWidth:         1280,
			WindowMinHeight:            520,
			WindowMinWidth:             640,
			WorkContentInset:           34,
			WorkPaneRise:               8,
			WorkingFlakeCount:          3,
			WorkingFlakeGapRatio:       0.1,
			WorkingFlakeHeightRatio:    0.5,
			WorkingFlakeWidthRatio:     0.2,
			WorkingStroke:              0,
		},
		Spring: Springs{
			Mark: Spring{0, 0},
			Move: Spring{0, 0},
		},
		Type: Types{
			Body:     TypeStyle{"sans", 400, 14, 20},
			Caption:  TypeStyle{"sans", 400, 12, 16},
			Detail:   TypeStyle{"sans", 400, 13, 18},
			Group:    TypeStyle{"sans", 500, 12, 16},
			Label:    TypeStyle{"sans", 500, 13, 16},
			Mono:     TypeStyle{"mono", 400, 10, 16},
			MonoSm:   TypeStyle{"mono", 400, 9, 15},
			Name:     TypeStyle{"sans", 700, 52, 56},
			Proof:    TypeStyle{"sans", 400, 15, 21},
			Row:      TypeStyle{"sans", 500, 15, 20},
			Section:  TypeStyle{"sans", 700, 21, 28},
			Sentence: TypeStyle{"sans", 700, 34, 40},
			Title:    TypeStyle{"sans", 500, 15, 20},
		},
	},
	Material: {
		Round:   true,
		Desktop: true,
		Steps:   [][2]float32{{3, 4}, {5, 8}, {8, 12}, {12, 16}, {99, 28}},
		Alpha: Alphas{
			Disabled:    0.38,
			FocusFill:   0.1,
			Hatch:       0,
			HoverFill:   0.08,
			HoverInk:    0.08,
			HoverPlane:  0.08,
			OnSel2:      0.2,
			PressFill:   0.1,
			PressPlane:  0.06,
			PressRow:    0.1,
			ScrimDark:   0.32,
			ScrimLight:  0.32,
			SelMix:      0.5,
			WorkingBase: 0.55,
		},
		Corner: Corners{
			Badge:           999,
			Button:          999,
			ButtonPress:     8,
			Card:            12,
			Chip:            12,
			ChipOn:          999,
			ChipPress:       8,
			Dialog:          28,
			Drawer:          16,
			Fab:             16,
			FabPress:        16,
			Field:           4,
			FieldPress:      4,
			IconButton:      999,
			IconButtonPress: 8,
			Key:             4,
			Menu:            16,
			MenuItem:        4,
			MenuItemEdge:    12,
			Nav:             999,
			Pane:            16,
			Progress:        999,
			RailItem:        999,
			Row:             16,
			RowHover:        12,
			RowInner:        4,
			Search:          999,
			Segment:         8,
			SegmentOn:       999,
			SegmentPress:    4,
			SegmentTrack:    999,
			Slider:          8,
			Snackbar:        4,
			SplitInner:      4,
			SplitInnerPress: 12,
			Swatch:          999,
			SwitchKnob:      999,
			SwitchTrack:     999,
			Tab:             0,
			TabMark:         3,
			Thumb:           999,
			Tile:            12,
			Toolbar:         999,
			Tooltip:         4,
		},
		Look: Looks{
			Badge:        "dot",
			Changed:      "dot",
			Disabled:     "tone",
			Engraved:     false,
			FillShift:    "ink",
			Icons:        "Material Symbols Rounded",
			Layer:        true,
			Mark:         "grow",
			Open:         "grow",
			Progress:     "gap",
			Ripple:       true,
			Rows:         "segmented",
			Segments:     "joined",
			Slider:       "bar",
			SnackbarLife: false,
			Swatch:       "plain",
			TabMark:      "label",
			Working:      "shapes",
		},
		Motion: Motions{
			BladeFlex:     280 * time.Millisecond,
			CountUp:       640 * time.Millisecond,
			Curve:         [4]float32{0.2, 0, 0, 1},
			CurveClose:    [4]float32{0.3, 0, 0.8, 0.15},
			CurveMark:     [4]float32{0.29, 0.23, 0.21, 1.44},
			CurveMorph:    [4]float32{0.28, 0.11, 0.22, 1},
			CurveMove:     [4]float32{0.24, 0.15, 0.2, 1.19},
			CurveOpen:     [4]float32{0.05, 0.7, 0.1, 1},
			CurveTint:     [4]float32{0.23, 0.18, 0.15, 1},
			DialogIn:      400 * time.Millisecond,
			DialogOut:     150 * time.Millisecond,
			DrawerIn:      398 * time.Millisecond,
			DrawerOut:     125 * time.Millisecond,
			DropdownIn:    213 * time.Millisecond,
			DropdownOut:   114 * time.Millisecond,
			Effects:       175 * time.Millisecond,
			EffectsFast:   114 * time.Millisecond,
			EffectsSlow:   248 * time.Millisecond,
			Field:         175 * time.Millisecond,
			FocusIn:       120 * time.Millisecond,
			FocusOut:      100 * time.Millisecond,
			Glide:         324 * time.Millisecond,
			GlideMax:      324 * time.Millisecond,
			Highlight:     1600 * time.Millisecond,
			HoverIn:       150 * time.Millisecond,
			HoverOut:      150 * time.Millisecond,
			MenuIn:        213 * time.Millisecond,
			MenuOut:       114 * time.Millisecond,
			Morph:         560 * time.Millisecond,
			Navigate:      200 * time.Millisecond,
			Notch:         200 * time.Millisecond,
			PlacardIn:     213 * time.Millisecond,
			PlacardLife:   10000 * time.Millisecond,
			PlacardOut:    114 * time.Millisecond,
			Press:         175 * time.Millisecond,
			Reveal:        446 * time.Millisecond,
			RevealStagger: 45 * time.Millisecond,
			RippleFade:    150 * time.Millisecond,
			RippleGrow:    450 * time.Millisecond,
			Seal:          1480 * time.Millisecond,
			Select:        213 * time.Millisecond,
			Spatial:       324 * time.Millisecond,
			SpatialFast:   213 * time.Millisecond,
			SpatialSlow:   446 * time.Millisecond,
			Sweep:         1280 * time.Millisecond,
			SwitchMove:    213 * time.Millisecond,
			TooltipDelay:  500 * time.Millisecond,
			TooltipIn:     213 * time.Millisecond,
			Unfold:        324 * time.Millisecond,
			WakeFollow:    75 * time.Millisecond,
			WakeSettle:    155 * time.Millisecond,
			Wheel:         140 * time.Millisecond,
			Working:       900 * time.Millisecond,
		},
		Paint: Paints{
			Badge:            "jasper",
			BadgeInk:         "onSel",
			ButtonLine:       "none",
			ButtonLineInk:    "fg2",
			ButtonLineStroke: "vein",
			ButtonQuietInk:   "goldInk",
			ButtonTonal:      "container",
			ButtonTonalInk:   "containerInk",
			Card:             "stone3",
			CardStroke:       "none",
			Chip:             "none",
			ChipInk:          "fg2",
			ChipOn:           "container",
			ChipOnInk:        "containerInk",
			ChipStroke:       "vein",
			Dialog:           "stone4",
			DialogStroke:     "none",
			DialogText:       "fg2",
			DialogTitle:      "fg",
			Field:            "none",
			FieldFocus:       "sel",
			FieldLabel:       "fg2",
			FieldLabelFocus:  "sel",
			FieldLine:        "none",
			FieldStroke:      "edge",
			Focus:            "secondary",
			FocusInner:       "none",
			IconInk:          "fg2",
			Key:              "field",
			KeyStroke:        "none",
			ListPane:         "stone1",
			Menu:             "stone4|stone1",
			MenuOn:           "accentContainer",
			MenuOnInk:        "accentContainerInk",
			MenuStroke:       "none",
			Nav:              "none",
			NavInk:           "fg2",
			NavOn:            "container",
			NavOnInk:         "containerInk",
			Pane:             "ground",
			PaneStroke:       "none",
			Progress:         "sel",
			ProgressRest:     "container",
			ProgressStop:     "sel",
			RailOn:           "container",
			RailOnInk:        "containerInk",
			RailOnLabel:      "secondary",
			Row:              "none",
			RowInk:           "fg",
			RowLine:          "none",
			RowOn:            "container",
			RowOnInk:         "containerInk",
			RowPlane:         "stone3",
			Scrim:            "scrim",
			Search:           "stone4",
			SearchStroke:     "none",
			Section:          "goldInk",
			Segment:          "container",
			SegmentInk:       "containerInk",
			SegmentOn:        "secondary",
			SegmentOnInk:     "secondaryInk",
			SegmentStroke:    "none",
			SegmentTrack:     "none",
			Side:             "stone3",
			SliderFill:       "sel",
			SliderHandle:     "sel",
			SliderKnob:       "none",
			SliderRest:       "container",
			SliderStop:       "containerInk",
			Snackbar:         "inverse",
			SnackbarAction:   "inverseAccent",
			SnackbarInk:      "inverseInk",
			SnackbarStroke:   "none",
			SwatchRing:       "sel",
			SwitchHalo:       "fg@0.1",
			SwitchOff:        "field",
			SwitchOffKnob:    "edge",
			SwitchOffKnobHot: "fg2",
			SwitchOffStroke:  "edge",
			SwitchOn:         "sel",
			SwitchOnKnob:     "onSel",
			SwitchOnKnobHot:  "primaryContainer",
			TabInk:           "fg2",
			TabLine:          "vein",
			TabMark:          "sel",
			TabOnInk:         "goldInk",
			Thumb:            "edge@0.7",
			ThumbActive:      "edge@0.95",
			Tooltip:          "inverse",
			TooltipInk:       "inverseInk",
			TooltipStroke:    "none",
		},
		Shadow: Shadows{
			Card:     Shadow{0, 0, 0},
			Dialog:   Shadow{4, 12, 0.3},
			Menu:     Shadow{2, 6, 0.3},
			Snackbar: Shadow{4, 12, 0.3},
			Tooltip:  Shadow{0, 0, 0},
		},
		Size: Sizes{
			BadgeDot:                   6,
			BladeIndeterminateFraction: 0.25,
			BladeMarker:                2,
			BladeMeterAlertAt:          0.9,
			BladeTrack:                 4,
			BoardColumnsAt:             860,
			BoardMax:                   1240,
			BrandCutRatio:              0.22,
			BrandMark:                  40,
			BrandMarkCompact:           21,
			BrandOctagonApothemRatio:   0.28,
			BrandOutline:               1.5,
			BrandPointRatio:            0.045,
			BrandPointerFarRatio:       0.31,
			BrandPointerMidRatio:       0.14,
			BrandPointerNearRatio:      0.06,
			CardInset:                  16,
			CatalogueDialogWidth:       720,
			CatalogueGridGap:           4,
			CatalogueTileHeight:        128,
			CatalogueTileWidthMax:      260,
			CatalogueTileWidthMin:      200,
			ChartBaseline:              1,
			ChartHatchGap:              6,
			ChartHatchLine:             1,
			ChartLine:                  1.5,
			ChartTick:                  4,
			ControlPressCutGrow:        0,
			ControlPressSink:           0,
			DesignPreviewRatio:         1.6,
			DialogActionGap:            8,
			DialogActionsGap:           24,
			DialogConfirmFieldGap:      21,
			DialogEnterTravel:          12,
			DialogExitTravel:           8,
			DialogMargin:               16,
			DialogPadding:              24,
			DialogScaleRatio:           0.8,
			DialogTitleGap:             16,
			DialogWidth:                560,
			DraftAsideBelow:            600,
			DraftAsideFraction:         0.36,
			DraftAsideMax:              400,
			DraftAsideMin:              300,
			DraftFormMax:               600,
			DraftWideAt:                820,
			DrawerCrest:                60,
			DropdownCrest:              0,
			EmptyBodyMax:               420,
			EmptyFrame:                 72,
			EmptyIcon:                  48,
			FactsLabelWidth:            140,
			FactsRowHeight:             44,
			FilterCheck:                18,
			FilterCountGap:             6,
			FilterGap:                  8,
			FilterHeight:               32,
			FilterInset:                16,
			FilterStroke:               1,
			FlakeHeightRatio:           0.7,
			FlakeNominal:               9,
			FlakeOutline:               1.5,
			FlakeWidthRatio:            1.4,
			FocusCutGrow:               2,
			FocusRingGap:               2,
			FocusRingWidth:             3,
			GroupHeaderBottom:          6,
			GroupHeaderLeft:            6,
			GroupHeaderRight:           4,
			GroupHeaderTop:             14,
			Hairline:                   1,
			HeaderActionsGap:           21,
			HeaderBottom:               26,
			HeaderContentGap:           21,
			HeaderMark:                 44,
			HeaderMarkGap:              13,
			HeaderMarksGap:             4,
			HeaderNameCompactAt:        640,
			HeaderNoteGap:              4,
			HeaderProofGap:             8,
			HeaderSide:                 36,
			HeaderTop:                  30,
			IconPlaque:                 40,
			IconPlaqueIcon:             24,
			IconPlaqueIconSmall:        20,
			IconPlaqueSmall:            32,
			LiquidBow:                  2,
			LiquidInset:                10,
			ListExpanded:               384,
			ListInset:                  10,
			ListMedium:                 320,
			MenuDividerInset:           12,
			MenuIcon:                   20,
			MenuIconGap:                12,
			MenuInset:                  16,
			MenuItem:                   44,
			MenuItemGap:                0,
			MenuItemInset:              4,
			MenuPaddingVertical:        4,
			MenuShortcutGap:            13,
			MenuVisibleItemsCount:      10.5,
			MenuWidthMax:               280,
			MenuWidthMin:               220,
			MorphBow:                   19,
			NavBar:                     0,
			NavGap:                     8,
			NavHeight:                  40,
			NavIcon:                    24,
			NavInset:                   16,
			NewPlaqueHeight:            52,
			NewPlaqueHeightCompact:     40,
			NewPlaqueIcon:              21,
			NewPlaqueIconCompact:       20,
			NewPlaqueLabelGap:          2,
			NewPlaqueWidth:             62,
			NewPlaqueWidthCompact:      48,
			OpenScaleRatio:             0.8,
			PaneBodyGap:                8,
			PaneDecorStrip:             32,
			PaneGap:                    8,
			PaneRightWeb:               10,
			PaneTop:                    10,
			PickerArrow:                24,
			PickerArrowGap:             10,
			PickerHeight:               48,
			PickerHeightRow:            36,
			PickerInset:                16,
			PickerWidthMin:             160,
			PinnedTileMinHeight:        154,
			PlacardActionHeight:        32,
			PlacardActionInset:         13,
			PlacardBlade:               2,
			PlacardBottom:              12,
			PlacardHeight:              48,
			PlacardInset:               16,
			PlacardOvershoot:           2,
			PlacardRise:                8,
			PlacardStackCount:          3,
			PlacardStackGap:            8,
			PlacardSwellRatio:          0.26,
			PlacardTrailingInset:       8,
			PlacardWidthMax:            600,
			PlaqueGap:                  8,
			PlaqueGapSmall:             4,
			PlaqueHeight:               40,
			PlaqueHeightSmall:          32,
			PlaqueIcon:                 20,
			PlaqueIconSmall:            20,
			PlaqueInset:                16,
			PlaqueInsetSmall:           12,
			PlaqueWidthMin:             58,
			PopoverAnchorGap:           4,
			PopoverEnterTravel:         6,
			PopoverExitTravel:          4,
			ProgressGap:                4,
			ProgressStop:               4,
			RailBottomColumns:          5,
			RailBottomHeight:           64,
			RailDestinationCompact:     48,
			RailDestinationExpanded:    64,
			RailDestinationIcon:        24,
			RailDestinationMedium:      56,
			RailExpanded:               96,
			RailHomeExpanded:           56,
			RailHomeMedium:             48,
			RailHomeTop:                16,
			RailItemBottomInset:        16,
			RailItemLabelGap:           4,
			RailMarkHeight:             32,
			RailMarkWidth:              56,
			RailMedium:                 80,
			RailNewYExpanded:           168,
			RailNewYMedium:             152,
			RailStartExpanded:          96,
			RailStartMedium:            88,
			RailTileGap:                4,
			RowControlGap:              12,
			RowDivider:                 0,
			RowHeight:                  56,
			RowHeightTall:              72,
			RowInset:                   16,
			RowListGap:                 4,
			RowListWheelNotch:          120,
			RowPadding:                 12,
			ScrollThumb:                8,
			ScrollThumbInset:           2,
			ScrollThumbMin:             24,
			SearchClear:                32,
			SearchClearInset:           4,
			SearchHeight:               48,
			SearchIcon:                 24,
			SearchIconInset:            16,
			SearchLeading:              52,
			SearchWidth:                280,
			SectionIndexGap:            34,
			SectionIndexInset:          13,
			SectionIndexRow:            48,
			SectionIndexRowGap:         4,
			SectionIndexWidth:          200,
			SectionInset:               0,
			SegmentGap:                 2,
			SegmentHeight:              40,
			SegmentHeightRow:           32,
			SegmentInset:               0,
			SegmentLabelInset:          16,
			SettingsChoiceMin:          240,
			SettingsControlMax:         320,
			SettingsDetailGap:          2,
			SettingsExpandedMax:        994,
			SettingsFieldMax:           420,
			SettingsInsetSide:          36,
			SettingsInsetVertical:      34,
			SettingsMediumMax:          760,
			SettingsRowGap:             2,
			SettingsTextMeasureMax:     720,
			SkeletonBarGap:             8,
			SkeletonBarHeight:          8,
			SkeletonBarLongFraction:    0.6,
			SkeletonBarShortFraction:   0.35,
			SkeletonInset:              16,
			SlabBelow:                  24,
			SlabInset:                  16,
			SlabTitleGap:               8,
			SliderGap:                  6,
			SliderHandleHeight:         44,
			SliderHandlePress:          2,
			SliderHandleWidth:          4,
			SliderHeight:               44,
			SliderInnerCorner:          2,
			SliderKeyboardStep:         0.05,
			SliderKnobInner:            0,
			SliderStop:                 4,
			SliderTrack:                16,
			SliderWidth:                200,
			SplitPlaqueGap:             2,
			SplitPlaqueMoreWidth:       48,
			StepperGap:                 8,
			StepperUnitGap:             4,
			Swatch:                     32,
			TabletHeight:               72,
			TabletHeightCompact:        56,
			TabletInsetLeft:            16,
			TabletInsetRight:           12,
			TabletMark:                 32,
			TabletMarkGap:              13,
			TabletProgress:             2,
			TabletTrailingMin:          72,
			TabsBaseline:               1,
			TabsBlade:                  3,
			TabsHeight:                 48,
			TabsLabelExtra:             32,
			TabsMaxCount:               5,
			TextFieldDefaultWidth:      240,
			TextFieldHeight:            48,
			TextFieldHeightRow:         36,
			TextFieldHelpGap:           4,
			TextFieldHelpInset:         16,
			TextFieldInset:             16,
			TextFieldInsetRow:          12,
			TextFieldLabelGap:          4,
			TextFieldLine:              0,
			TextFieldLineFocus:         0,
			TextFieldSecretAction:      32,
			TextFieldSecretInset:       8,
			TextFieldStroke:            1,
			TextFieldStrokeFocus:       2,
			ToggleCheck:                16,
			ToggleHalo:                 40,
			ToggleHeight:               32,
			ToggleInset:                4,
			ToggleKnob:                 16,
			ToggleKnobOn:               24,
			ToggleKnobPress:            28,
			ToggleLabelGap:             12,
			ToggleStroke:               2,
			ToggleWidth:                52,
			TooltipAnchorGap:           4,
			TooltipPaddingHorizontal:   8,
			TooltipPaddingVertical:     4,
			TooltipTravel:              8,
			TooltipWidthMax:            200,
			WakeReach:                  120,
			WakeSwell:                  7,
			WindowDefaultHeight:        800,
			WindowDefaultWidth:         1280,
			WindowMinHeight:            520,
			WindowMinWidth:             640,
			WorkContentInset:           34,
			WorkPaneRise:               28,
			WorkingFlakeCount:          3,
			WorkingFlakeGapRatio:       0.1,
			WorkingFlakeHeightRatio:    0.5,
			WorkingFlakeWidthRatio:     0.2,
			WorkingStroke:              4,
		},
		Spring: Springs{
			Mark: Spring{0.6, 800},
			Move: Spring{0.8, 380},
		},
		Type: Types{
			Body:     TypeStyle{"sans", 400, 14, 20},
			Caption:  TypeStyle{"sans", 400, 12, 16},
			Detail:   TypeStyle{"sans", 400, 14, 20},
			Group:    TypeStyle{"sans", 500, 14, 20},
			Label:    TypeStyle{"sans", 500, 14, 20},
			Mono:     TypeStyle{"mono", 400, 11, 16},
			MonoSm:   TypeStyle{"mono", 400, 11, 16},
			Name:     TypeStyle{"sans", 400, 36, 44},
			Proof:    TypeStyle{"sans", 400, 16, 24},
			Row:      TypeStyle{"sans", 400, 16, 24},
			Section:  TypeStyle{"sans", 400, 22, 28},
			Sentence: TypeStyle{"sans", 400, 28, 36},
			Title:    TypeStyle{"sans", 500, 16, 24},
		},
	},
	Adwaita: {
		Round:   true,
		Desktop: true,
		Steps:   [][2]float32{{3, 6}, {5, 9}, {8, 12}, {99, 18}},
		Alpha: Alphas{
			Disabled:    0.5,
			FocusFill:   0,
			Hatch:       0,
			HoverFill:   0.1,
			HoverInk:    0.07,
			HoverPlane:  0.03,
			OnSel2:      0.2,
			PressFill:   0.2,
			PressPlane:  0.06,
			PressRow:    0.08,
			ScrimDark:   0.4,
			ScrimLight:  0.2,
			SelMix:      0.5,
			WorkingBase: 0.55,
		},
		Corner: Corners{
			Badge:           999,
			Button:          9,
			ButtonPress:     9,
			Card:            12,
			Chip:            999,
			ChipOn:          999,
			ChipPress:       999,
			Dialog:          15,
			Drawer:          15,
			Fab:             9,
			FabPress:        9,
			Field:           9,
			FieldPress:      9,
			IconButton:      9,
			IconButtonPress: 9,
			Key:             6,
			Menu:            15,
			MenuItem:        9,
			MenuItemEdge:    9,
			Nav:             9,
			Pane:            0,
			Progress:        999,
			RailItem:        9,
			Row:             12,
			RowHover:        12,
			RowInner:        0,
			Search:          9,
			Segment:         6,
			SegmentOn:       6,
			SegmentPress:    6,
			SegmentTrack:    9,
			Slider:          999,
			Snackbar:        999,
			SplitInner:      0,
			SplitInnerPress: 0,
			Swatch:          9,
			SwitchKnob:      999,
			SwitchTrack:     999,
			Tab:             9,
			TabMark:         9,
			Thumb:           999,
			Tile:            12,
			Toolbar:         15,
			Tooltip:         9,
		},
		Look: Looks{
			Badge:        "dot",
			Changed:      "word",
			Disabled:     "fade",
			Engraved:     false,
			FillShift:    "ink",
			Icons:        "Material Symbols Rounded",
			Layer:        true,
			Mark:         "fade",
			Open:         "grow",
			Progress:     "bar",
			Ripple:       false,
			Rows:         "boxed",
			Segments:     "track",
			Slider:       "knob",
			SnackbarLife: false,
			Swatch:       "plain",
			TabMark:      "plane",
			Working:      "ring",
		},
		Motion: Motions{
			BladeFlex:     280 * time.Millisecond,
			CountUp:       640 * time.Millisecond,
			Curve:         [4]float32{0.25, 0.46, 0.45, 0.94},
			CurveClose:    [4]float32{0.33, 1, 0.68, 1},
			CurveMark:     [4]float32{0.33, 1, 0.68, 1},
			CurveMorph:    [4]float32{0.28, 0.11, 0.22, 1},
			CurveMove:     [4]float32{0.33, 1, 0.68, 1},
			CurveOpen:     [4]float32{0.29, 0.23, 0.21, 1.42},
			CurveTint:     [4]float32{0.25, 0.46, 0.45, 0.94},
			DialogIn:      270 * time.Millisecond,
			DialogOut:     126 * time.Millisecond,
			DrawerIn:      250 * time.Millisecond,
			DrawerOut:     250 * time.Millisecond,
			DropdownIn:    0 * time.Millisecond,
			DropdownOut:   0 * time.Millisecond,
			Effects:       200 * time.Millisecond,
			EffectsFast:   200 * time.Millisecond,
			EffectsSlow:   250 * time.Millisecond,
			Field:         200 * time.Millisecond,
			FocusIn:       120 * time.Millisecond,
			FocusOut:      100 * time.Millisecond,
			Glide:         200 * time.Millisecond,
			GlideMax:      200 * time.Millisecond,
			Highlight:     1600 * time.Millisecond,
			HoverIn:       200 * time.Millisecond,
			HoverOut:      200 * time.Millisecond,
			MenuIn:        0 * time.Millisecond,
			MenuOut:       0 * time.Millisecond,
			Morph:         560 * time.Millisecond,
			Navigate:      200 * time.Millisecond,
			Notch:         200 * time.Millisecond,
			PlacardIn:     250 * time.Millisecond,
			PlacardLife:   5000 * time.Millisecond,
			PlacardOut:    200 * time.Millisecond,
			Press:         200 * time.Millisecond,
			Reveal:        200 * time.Millisecond,
			RevealStagger: 40 * time.Millisecond,
			RippleFade:    0 * time.Millisecond,
			RippleGrow:    0 * time.Millisecond,
			Seal:          1480 * time.Millisecond,
			Select:        200 * time.Millisecond,
			Spatial:       250 * time.Millisecond,
			SpatialFast:   200 * time.Millisecond,
			SpatialSlow:   400 * time.Millisecond,
			Sweep:         1280 * time.Millisecond,
			SwitchMove:    100 * time.Millisecond,
			TooltipDelay:  500 * time.Millisecond,
			TooltipIn:     0 * time.Millisecond,
			Unfold:        250 * time.Millisecond,
			WakeFollow:    75 * time.Millisecond,
			WakeSettle:    155 * time.Millisecond,
			Wheel:         140 * time.Millisecond,
			Working:       900 * time.Millisecond,
		},
		Paint: Paints{
			Badge:            "sel",
			BadgeInk:         "onSel",
			ButtonLine:       "fg@0.1",
			ButtonLineInk:    "fg",
			ButtonLineStroke: "none",
			ButtonQuietInk:   "fg",
			ButtonTonal:      "fg@0.1",
			ButtonTonalInk:   "fg",
			Card:             "stone4|ground",
			CardStroke:       "none",
			Chip:             "fg@0.1",
			ChipInk:          "fg",
			ChipOn:           "fg@0.2",
			ChipOnInk:        "fg",
			ChipStroke:       "none",
			Dialog:           "stone4|ground",
			DialogStroke:     "none",
			DialogText:       "fg",
			DialogTitle:      "fg",
			Field:            "fg@0.1",
			FieldFocus:       "sel",
			FieldLabel:       "fg2",
			FieldLabelFocus:  "sel",
			FieldLine:        "none",
			FieldStroke:      "none",
			Focus:            "sel",
			FocusInner:       "none",
			IconInk:          "fg",
			Key:              "fg@0.1",
			KeyStroke:        "none",
			ListPane:         "stone3",
			Menu:             "stone4|ground",
			MenuOn:           "fg@0.1",
			MenuOnInk:        "fg",
			MenuStroke:       "none",
			Nav:              "none",
			NavInk:           "fg",
			NavOn:            "fg@0.1",
			NavOnInk:         "fg",
			Pane:             "ground|stone1",
			PaneStroke:       "none",
			Progress:         "sel",
			ProgressRest:     "fg@0.15",
			ProgressStop:     "none",
			RailOn:           "fg@0.1",
			RailOnInk:        "fg",
			RailOnLabel:      "fg",
			Row:              "none",
			RowInk:           "fg",
			RowLine:          "vein",
			RowOn:            "sel@0.25",
			RowOnInk:         "fg",
			RowPlane:         "stone4|ground",
			Scrim:            "scrim",
			Search:           "fg@0.1",
			SearchStroke:     "none",
			Section:          "fg",
			Segment:          "none",
			SegmentInk:       "fg",
			SegmentOn:        "fg@0.2|ground",
			SegmentOnInk:     "fg",
			SegmentStroke:    "none",
			SegmentTrack:     "fg@0.1",
			Side:             "stone3",
			SliderFill:       "sel",
			SliderHandle:     "white",
			SliderKnob:       "none",
			SliderRest:       "fg@0.15",
			SliderStop:       "none",
			Snackbar:         "stone4|inverse",
			SnackbarAction:   "fg|inverseInk",
			SnackbarInk:      "fg|inverseInk",
			SnackbarStroke:   "none",
			SwatchRing:       "sel",
			SwitchHalo:       "none",
			SwitchOff:        "fg@0.15",
			SwitchOffKnob:    "white",
			SwitchOffKnobHot: "white",
			SwitchOffStroke:  "none",
			SwitchOn:         "sel",
			SwitchOnKnob:     "white",
			SwitchOnKnobHot:  "white",
			TabInk:           "fg2",
			TabLine:          "none",
			TabMark:          "fg@0.1",
			TabOnInk:         "fg",
			Thumb:            "fg@0.2",
			ThumbActive:      "fg@0.6",
			Tooltip:          "stone4|inverse",
			TooltipInk:       "fg|inverseInk",
			TooltipStroke:    "none",
		},
		Shadow: Shadows{
			Card:     Shadow{1, 3, 0.07},
			Dialog:   Shadow{2, 14, 0.25},
			Menu:     Shadow{2, 10, 0.2},
			Snackbar: Shadow{1, 5, 0.2},
			Tooltip:  Shadow{0, 0, 0},
		},
		Size: Sizes{
			BadgeDot:                   6,
			BladeIndeterminateFraction: 0.25,
			BladeMarker:                2,
			BladeMeterAlertAt:          0.9,
			BladeTrack:                 8,
			BoardColumnsAt:             860,
			BoardMax:                   1240,
			BrandCutRatio:              0.22,
			BrandMark:                  40,
			BrandMarkCompact:           21,
			BrandOctagonApothemRatio:   0.28,
			BrandOutline:               1.5,
			BrandPointRatio:            0.045,
			BrandPointerFarRatio:       0.31,
			BrandPointerMidRatio:       0.14,
			BrandPointerNearRatio:      0.06,
			CardInset:                  12,
			CatalogueDialogWidth:       720,
			CatalogueGridGap:           4,
			CatalogueTileHeight:        128,
			CatalogueTileWidthMax:      260,
			CatalogueTileWidthMin:      200,
			ChartBaseline:              1,
			ChartHatchGap:              6,
			ChartHatchLine:             1,
			ChartLine:                  1.5,
			ChartTick:                  4,
			ControlPressCutGrow:        0,
			ControlPressSink:           0,
			DesignPreviewRatio:         1.6,
			DialogActionGap:            12,
			DialogActionsGap:           24,
			DialogConfirmFieldGap:      21,
			DialogEnterTravel:          12,
			DialogExitTravel:           8,
			DialogMargin:               16,
			DialogPadding:              24,
			DialogScaleRatio:           0.8,
			DialogTitleGap:             12,
			DialogWidth:                560,
			DraftAsideBelow:            600,
			DraftAsideFraction:         0.36,
			DraftAsideMax:              400,
			DraftAsideMin:              300,
			DraftFormMax:               600,
			DraftWideAt:                820,
			DrawerCrest:                60,
			DropdownCrest:              0,
			EmptyBodyMax:               420,
			EmptyFrame:                 72,
			EmptyIcon:                  96,
			FactsLabelWidth:            140,
			FactsRowHeight:             44,
			FilterCheck:                0,
			FilterCountGap:             6,
			FilterGap:                  6,
			FilterHeight:               30,
			FilterInset:                12,
			FilterStroke:               0,
			FlakeHeightRatio:           0.7,
			FlakeNominal:               9,
			FlakeOutline:               1.5,
			FlakeWidthRatio:            1.4,
			FocusCutGrow:               2,
			FocusRingGap:               1,
			FocusRingWidth:             2,
			GroupHeaderBottom:          6,
			GroupHeaderLeft:            6,
			GroupHeaderRight:           4,
			GroupHeaderTop:             14,
			Hairline:                   1,
			HeaderActionsGap:           21,
			HeaderBottom:               26,
			HeaderContentGap:           21,
			HeaderMark:                 44,
			HeaderMarkGap:              13,
			HeaderMarksGap:             4,
			HeaderNameCompactAt:        640,
			HeaderNoteGap:              4,
			HeaderProofGap:             8,
			HeaderSide:                 36,
			HeaderTop:                  30,
			IconPlaque:                 34,
			IconPlaqueIcon:             16,
			IconPlaqueIconSmall:        16,
			IconPlaqueSmall:            30,
			LiquidBow:                  2,
			LiquidInset:                10,
			ListExpanded:               384,
			ListInset:                  10,
			ListMedium:                 320,
			MenuDividerInset:           6,
			MenuIcon:                   16,
			MenuIconGap:                12,
			MenuInset:                  12,
			MenuItem:                   32,
			MenuItemGap:                0,
			MenuItemInset:              6,
			MenuPaddingVertical:        6,
			MenuShortcutGap:            13,
			MenuVisibleItemsCount:      10.5,
			MenuWidthMax:               360,
			MenuWidthMin:               160,
			MorphBow:                   19,
			NavBar:                     0,
			NavGap:                     12,
			NavHeight:                  42,
			NavIcon:                    16,
			NavInset:                   14,
			NewPlaqueHeight:            52,
			NewPlaqueHeightCompact:     40,
			NewPlaqueIcon:              21,
			NewPlaqueIconCompact:       20,
			NewPlaqueLabelGap:          2,
			NewPlaqueWidth:             62,
			NewPlaqueWidthCompact:      48,
			OpenScaleRatio:             1,
			PaneBodyGap:                8,
			PaneDecorStrip:             32,
			PaneGap:                    0,
			PaneRightWeb:               10,
			PaneTop:                    10,
			PickerArrow:                16,
			PickerArrowGap:             10,
			PickerHeight:               34,
			PickerHeightRow:            34,
			PickerInset:                12,
			PickerWidthMin:             160,
			PinnedTileMinHeight:        154,
			PlacardActionHeight:        32,
			PlacardActionInset:         13,
			PlacardBlade:               2,
			PlacardBottom:              24,
			PlacardHeight:              46,
			PlacardInset:               16,
			PlacardOvershoot:           2,
			PlacardRise:                8,
			PlacardStackCount:          3,
			PlacardStackGap:            8,
			PlacardSwellRatio:          0.26,
			PlacardTrailingInset:       6,
			PlacardWidthMax:            450,
			PlaqueGap:                  6,
			PlaqueGapSmall:             6,
			PlaqueHeight:               34,
			PlaqueHeightSmall:          30,
			PlaqueIcon:                 16,
			PlaqueIconSmall:            16,
			PlaqueInset:                17,
			PlaqueInsetSmall:           12,
			PlaqueWidthMin:             0,
			PopoverAnchorGap:           6,
			PopoverEnterTravel:         6,
			PopoverExitTravel:          4,
			ProgressGap:                0,
			ProgressStop:               0,
			RailBottomColumns:          5,
			RailBottomHeight:           64,
			RailDestinationCompact:     48,
			RailDestinationExpanded:    64,
			RailDestinationIcon:        20,
			RailDestinationMedium:      56,
			RailExpanded:               88,
			RailHomeExpanded:           56,
			RailHomeMedium:             48,
			RailHomeTop:                16,
			RailItemBottomInset:        16,
			RailItemLabelGap:           4,
			RailMarkHeight:             0,
			RailMarkWidth:              0,
			RailMedium:                 72,
			RailNewYExpanded:           168,
			RailNewYMedium:             152,
			RailStartExpanded:          96,
			RailStartMedium:            88,
			RailTileGap:                4,
			RowControlGap:              12,
			RowDivider:                 1,
			RowHeight:                  54,
			RowHeightTall:              54,
			RowInset:                   14,
			RowListGap:                 4,
			RowListWheelNotch:          120,
			RowPadding:                 8,
			ScrollThumb:                8,
			ScrollThumbInset:           2,
			ScrollThumbMin:             40,
			SearchClear:                32,
			SearchClearInset:           2,
			SearchHeight:               34,
			SearchIcon:                 16,
			SearchIconInset:            9,
			SearchLeading:              36,
			SearchWidth:                280,
			SectionIndexGap:            34,
			SectionIndexInset:          13,
			SectionIndexRow:            48,
			SectionIndexRowGap:         4,
			SectionIndexWidth:          200,
			SectionInset:               0,
			SegmentGap:                 0,
			SegmentHeight:              34,
			SegmentHeightRow:           34,
			SegmentInset:               3,
			SegmentLabelInset:          12,
			SettingsChoiceMin:          240,
			SettingsControlMax:         320,
			SettingsDetailGap:          2,
			SettingsExpandedMax:        994,
			SettingsFieldMax:           420,
			SettingsInsetSide:          36,
			SettingsInsetVertical:      34,
			SettingsMediumMax:          760,
			SettingsRowGap:             1,
			SettingsTextMeasureMax:     720,
			SkeletonBarGap:             8,
			SkeletonBarHeight:          8,
			SkeletonBarLongFraction:    0.6,
			SkeletonBarShortFraction:   0.35,
			SkeletonInset:              16,
			SlabBelow:                  24,
			SlabInset:                  12,
			SlabTitleGap:               12,
			SliderGap:                  0,
			SliderHandleHeight:         20,
			SliderHandlePress:          20,
			SliderHandleWidth:          20,
			SliderHeight:               32,
			SliderInnerCorner:          0,
			SliderKeyboardStep:         0.05,
			SliderKnobInner:            0,
			SliderStop:                 0,
			SliderTrack:                4,
			SliderWidth:                200,
			SplitPlaqueGap:             1,
			SplitPlaqueMoreWidth:       34,
			StepperGap:                 8,
			StepperUnitGap:             4,
			Swatch:                     32,
			TabletHeight:               56,
			TabletHeightCompact:        48,
			TabletInsetLeft:            16,
			TabletInsetRight:           12,
			TabletMark:                 32,
			TabletMarkGap:              13,
			TabletProgress:             2,
			TabletTrailingMin:          72,
			TabsBaseline:               1,
			TabsBlade:                  3,
			TabsHeight:                 47,
			TabsLabelExtra:             24,
			TabsMaxCount:               5,
			TextFieldDefaultWidth:      240,
			TextFieldHeight:            34,
			TextFieldHeightRow:         34,
			TextFieldHelpGap:           4,
			TextFieldHelpInset:         12,
			TextFieldInset:             9,
			TextFieldInsetRow:          9,
			TextFieldLabelGap:          4,
			TextFieldLine:              0,
			TextFieldLineFocus:         0,
			TextFieldSecretAction:      32,
			TextFieldSecretInset:       2,
			TextFieldStroke:            1,
			TextFieldStrokeFocus:       2,
			ToggleCheck:                0,
			ToggleHalo:                 0,
			ToggleHeight:               26,
			ToggleInset:                3,
			ToggleKnob:                 20,
			ToggleKnobOn:               20,
			ToggleKnobPress:            20,
			ToggleLabelGap:             12,
			ToggleStroke:               0,
			ToggleWidth:                46,
			TooltipAnchorGap:           6,
			TooltipPaddingHorizontal:   10,
			TooltipPaddingVertical:     6,
			TooltipTravel:              8,
			TooltipWidthMax:            320,
			WakeReach:                  120,
			WakeSwell:                  7,
			WindowDefaultHeight:        800,
			WindowDefaultWidth:         1280,
			WindowMinHeight:            520,
			WindowMinWidth:             640,
			WorkContentInset:           34,
			WorkPaneRise:               8,
			WorkingFlakeCount:          3,
			WorkingFlakeGapRatio:       0.1,
			WorkingFlakeHeightRatio:    0.5,
			WorkingFlakeWidthRatio:     0.2,
			WorkingStroke:              2,
		},
		Spring: Springs{
			Mark: Spring{0, 0},
			Move: Spring{0, 0},
		},
		Type: Types{
			Body:     TypeStyle{"sans", 400, 15, 20},
			Caption:  TypeStyle{"sans", 400, 12, 16},
			Detail:   TypeStyle{"sans", 400, 13, 18},
			Group:    TypeStyle{"sans", 700, 13, 18},
			Label:    TypeStyle{"sans", 700, 14, 20},
			Mono:     TypeStyle{"mono", 400, 11, 16},
			MonoSm:   TypeStyle{"mono", 400, 10, 16},
			Name:     TypeStyle{"sans", 700, 32, 40},
			Proof:    TypeStyle{"sans", 400, 15, 21},
			Row:      TypeStyle{"sans", 400, 15, 20},
			Section:  TypeStyle{"sans", 700, 16, 22},
			Sentence: TypeStyle{"sans", 700, 24, 32},
			Title:    TypeStyle{"sans", 700, 15, 20},
		},
	},
	Fluent: {
		Round:   true,
		Desktop: true,
		Steps:   [][2]float32{{5, 4}, {99, 8}},
		Alpha: Alphas{
			Disabled:    0.4,
			FocusFill:   0,
			Hatch:       0,
			HoverFill:   0.1,
			HoverInk:    0.06,
			HoverPlane:  0.04,
			OnSel2:      0.2,
			PressFill:   0.2,
			PressPlane:  0.06,
			PressRow:    0.03,
			ScrimDark:   0.3,
			ScrimLight:  0.3,
			SelMix:      0.5,
			WorkingBase: 0.55,
		},
		Corner: Corners{
			Badge:           999,
			Button:          4,
			ButtonPress:     4,
			Card:            4,
			Chip:            4,
			ChipOn:          4,
			ChipPress:       4,
			Dialog:          8,
			Drawer:          8,
			Fab:             4,
			FabPress:        4,
			Field:           4,
			FieldPress:      4,
			IconButton:      4,
			IconButtonPress: 4,
			Key:             4,
			Menu:            8,
			MenuItem:        4,
			MenuItemEdge:    4,
			Nav:             4,
			Pane:            8,
			Progress:        1.5,
			RailItem:        4,
			Row:             4,
			RowHover:        4,
			RowInner:        4,
			Search:          4,
			Segment:         4,
			SegmentOn:       4,
			SegmentPress:    4,
			SegmentTrack:    4,
			Slider:          2,
			Snackbar:        8,
			SplitInner:      0,
			SplitInnerPress: 0,
			Swatch:          4,
			SwitchKnob:      999,
			SwitchTrack:     999,
			Tab:             4,
			TabMark:         1.5,
			Thumb:           999,
			Tile:            4,
			Toolbar:         8,
			Tooltip:         4,
		},
		Look: Looks{
			Badge:        "dot",
			Changed:      "word",
			Disabled:     "fade",
			Engraved:     false,
			FillShift:    "fade",
			Icons:        "Material Symbols Rounded",
			Layer:        true,
			Mark:         "fade",
			Open:         "unfold",
			Progress:     "bar",
			Ripple:       false,
			Rows:         "cards",
			Segments:     "track",
			Slider:       "knob",
			SnackbarLife: false,
			Swatch:       "plain",
			TabMark:      "short",
			Working:      "ring",
		},
		Motion: Motions{
			BladeFlex:     280 * time.Millisecond,
			CountUp:       640 * time.Millisecond,
			Curve:         [4]float32{0, 0, 0, 1},
			CurveClose:    [4]float32{1, 0, 1, 1},
			CurveMark:     [4]float32{0, 0, 0, 1},
			CurveMorph:    [4]float32{0.28, 0.11, 0.22, 1},
			CurveMove:     [4]float32{0, 0, 0, 1},
			CurveOpen:     [4]float32{0, 0, 0, 1},
			CurveTint:     [4]float32{0, 0, 1, 1},
			DialogIn:      250 * time.Millisecond,
			DialogOut:     167 * time.Millisecond,
			DrawerIn:      250 * time.Millisecond,
			DrawerOut:     167 * time.Millisecond,
			DropdownIn:    250 * time.Millisecond,
			DropdownOut:   83 * time.Millisecond,
			Effects:       167 * time.Millisecond,
			EffectsFast:   83 * time.Millisecond,
			EffectsSlow:   250 * time.Millisecond,
			Field:         83 * time.Millisecond,
			FocusIn:       120 * time.Millisecond,
			FocusOut:      100 * time.Millisecond,
			Glide:         600 * time.Millisecond,
			GlideMax:      600 * time.Millisecond,
			Highlight:     1600 * time.Millisecond,
			HoverIn:       83 * time.Millisecond,
			HoverOut:      83 * time.Millisecond,
			MenuIn:        250 * time.Millisecond,
			MenuOut:       83 * time.Millisecond,
			Morph:         560 * time.Millisecond,
			Navigate:      200 * time.Millisecond,
			Notch:         200 * time.Millisecond,
			PlacardIn:     250 * time.Millisecond,
			PlacardLife:   5000 * time.Millisecond,
			PlacardOut:    167 * time.Millisecond,
			Press:         83 * time.Millisecond,
			Reveal:        200 * time.Millisecond,
			RevealStagger: 40 * time.Millisecond,
			RippleFade:    0 * time.Millisecond,
			RippleGrow:    0 * time.Millisecond,
			Seal:          1480 * time.Millisecond,
			Select:        167 * time.Millisecond,
			Spatial:       250 * time.Millisecond,
			SpatialFast:   167 * time.Millisecond,
			SpatialSlow:   333 * time.Millisecond,
			Sweep:         1280 * time.Millisecond,
			SwitchMove:    167 * time.Millisecond,
			TooltipDelay:  800 * time.Millisecond,
			TooltipIn:     167 * time.Millisecond,
			Unfold:        333 * time.Millisecond,
			WakeFollow:    75 * time.Millisecond,
			WakeSettle:    155 * time.Millisecond,
			Wheel:         140 * time.Millisecond,
			Working:       900 * time.Millisecond,
		},
		Paint: Paints{
			Badge:            "sel",
			BadgeInk:         "onSel",
			ButtonLine:       "stone4|ground",
			ButtonLineInk:    "fg",
			ButtonLineStroke: "vein",
			ButtonQuietInk:   "fg",
			ButtonTonal:      "fg@0.06|stone4",
			ButtonTonalInk:   "fg",
			Card:             "stone4|ground",
			CardStroke:       "vein@0.7",
			Chip:             "stone4|ground",
			ChipInk:          "fg",
			ChipOn:           "sel",
			ChipOnInk:        "onSel",
			ChipStroke:       "vein",
			Dialog:           "stone4|ground",
			DialogStroke:     "vein",
			DialogText:       "fg",
			DialogTitle:      "fg",
			Field:            "stone4|ground",
			FieldFocus:       "vein",
			FieldLabel:       "fg",
			FieldLabelFocus:  "fg",
			FieldLine:        "sel",
			FieldStroke:      "vein",
			Focus:            "fg",
			FocusInner:       "ground",
			IconInk:          "fg",
			Key:              "stone4|ground",
			KeyStroke:        "vein",
			ListPane:         "ground",
			Menu:             "stone4|ground",
			MenuOn:           "fg@0.06",
			MenuOnInk:        "fg",
			MenuStroke:       "vein",
			Nav:              "none",
			NavInk:           "fg",
			NavOn:            "fg@0.06",
			NavOnInk:         "fg",
			Pane:             "stone3|stone1",
			PaneStroke:       "vein",
			Progress:         "sel",
			ProgressRest:     "fg3@0.5",
			ProgressStop:     "none",
			RailOn:           "fg@0.06",
			RailOnInk:        "fg",
			RailOnLabel:      "fg",
			Row:              "none",
			RowInk:           "fg",
			RowLine:          "none",
			RowOn:            "fg@0.12",
			RowOnInk:         "fg",
			RowPlane:         "stone4|ground",
			Scrim:            "scrim",
			Search:           "stone4|ground",
			SearchStroke:     "vein",
			Section:          "fg",
			Segment:          "none",
			SegmentInk:       "fg",
			SegmentOn:        "fg@0.12|ground",
			SegmentOnInk:     "fg",
			SegmentStroke:    "vein",
			SegmentTrack:     "fg@0.04",
			Side:             "ground|stone3",
			SliderFill:       "sel",
			SliderHandle:     "stone4|ground",
			SliderKnob:       "sel",
			SliderRest:       "fg3",
			SliderStop:       "none",
			Snackbar:         "stone4|ground",
			SnackbarAction:   "fg",
			SnackbarInk:      "fg",
			SnackbarStroke:   "vein",
			SwatchRing:       "fg",
			SwitchHalo:       "none",
			SwitchOff:        "none",
			SwitchOffKnob:    "fg2",
			SwitchOffKnobHot: "fg2",
			SwitchOffStroke:  "fg3",
			SwitchOn:         "sel",
			SwitchOnKnob:     "onSel",
			SwitchOnKnobHot:  "onSel",
			TabInk:           "fg",
			TabLine:          "none",
			TabMark:          "sel",
			TabOnInk:         "fg",
			Thumb:            "fg3",
			ThumbActive:      "fg2",
			Tooltip:          "stone4|ground",
			TooltipInk:       "fg",
			TooltipStroke:    "vein",
		},
		Shadow: Shadows{
			Card:     Shadow{0, 0, 0},
			Dialog:   Shadow{32, 64, 0.28},
			Menu:     Shadow{8, 16, 0.2},
			Snackbar: Shadow{4, 16, 0.2},
			Tooltip:  Shadow{4, 8, 0.2},
		},
		Size: Sizes{
			BadgeDot:                   6,
			BladeIndeterminateFraction: 0.25,
			BladeMarker:                2,
			BladeMeterAlertAt:          0.9,
			BladeTrack:                 3,
			BoardColumnsAt:             860,
			BoardMax:                   1240,
			BrandCutRatio:              0.22,
			BrandMark:                  40,
			BrandMarkCompact:           21,
			BrandOctagonApothemRatio:   0.28,
			BrandOutline:               1.5,
			BrandPointRatio:            0.045,
			BrandPointerFarRatio:       0.31,
			BrandPointerMidRatio:       0.14,
			BrandPointerNearRatio:      0.06,
			CardInset:                  16,
			CatalogueDialogWidth:       720,
			CatalogueGridGap:           4,
			CatalogueTileHeight:        128,
			CatalogueTileWidthMax:      260,
			CatalogueTileWidthMin:      200,
			ChartBaseline:              1,
			ChartHatchGap:              6,
			ChartHatchLine:             1,
			ChartLine:                  1.5,
			ChartTick:                  4,
			ControlPressCutGrow:        0,
			ControlPressSink:           0,
			DesignPreviewRatio:         1.6,
			DialogActionGap:            8,
			DialogActionsGap:           24,
			DialogConfirmFieldGap:      21,
			DialogEnterTravel:          12,
			DialogExitTravel:           8,
			DialogMargin:               16,
			DialogPadding:              24,
			DialogScaleRatio:           1.05,
			DialogTitleGap:             12,
			DialogWidth:                548,
			DraftAsideBelow:            600,
			DraftAsideFraction:         0.36,
			DraftAsideMax:              400,
			DraftAsideMin:              300,
			DraftFormMax:               600,
			DraftWideAt:                820,
			DrawerCrest:                60,
			DropdownCrest:              0,
			EmptyBodyMax:               420,
			EmptyFrame:                 72,
			EmptyIcon:                  48,
			FactsLabelWidth:            140,
			FactsRowHeight:             44,
			FilterCheck:                0,
			FilterCountGap:             6,
			FilterGap:                  8,
			FilterHeight:               32,
			FilterInset:                11,
			FilterStroke:               1,
			FlakeHeightRatio:           0.7,
			FlakeNominal:               9,
			FlakeOutline:               1.5,
			FlakeWidthRatio:            1.4,
			FocusCutGrow:               2,
			FocusRingGap:               1,
			FocusRingWidth:             2,
			GroupHeaderBottom:          6,
			GroupHeaderLeft:            6,
			GroupHeaderRight:           4,
			GroupHeaderTop:             14,
			Hairline:                   1,
			HeaderActionsGap:           21,
			HeaderBottom:               26,
			HeaderContentGap:           21,
			HeaderMark:                 44,
			HeaderMarkGap:              13,
			HeaderMarksGap:             4,
			HeaderNameCompactAt:        640,
			HeaderNoteGap:              4,
			HeaderProofGap:             8,
			HeaderSide:                 36,
			HeaderTop:                  30,
			IconPlaque:                 32,
			IconPlaqueIcon:             16,
			IconPlaqueIconSmall:        16,
			IconPlaqueSmall:            28,
			LiquidBow:                  2,
			LiquidInset:                10,
			ListExpanded:               384,
			ListInset:                  10,
			ListMedium:                 320,
			MenuDividerInset:           0,
			MenuIcon:                   16,
			MenuIconGap:                12,
			MenuInset:                  11,
			MenuItem:                   32,
			MenuItemGap:                2,
			MenuItemInset:              4,
			MenuPaddingVertical:        4,
			MenuShortcutGap:            13,
			MenuVisibleItemsCount:      10.5,
			MenuWidthMax:               360,
			MenuWidthMin:               220,
			MorphBow:                   19,
			NavBar:                     3,
			NavGap:                     12,
			NavHeight:                  36,
			NavIcon:                    16,
			NavInset:                   12,
			NewPlaqueHeight:            52,
			NewPlaqueHeightCompact:     40,
			NewPlaqueIcon:              21,
			NewPlaqueIconCompact:       20,
			NewPlaqueLabelGap:          2,
			NewPlaqueWidth:             62,
			NewPlaqueWidthCompact:      48,
			OpenScaleRatio:             1,
			PaneBodyGap:                8,
			PaneDecorStrip:             32,
			PaneGap:                    0,
			PaneRightWeb:               10,
			PaneTop:                    10,
			PickerArrow:                12,
			PickerArrowGap:             10,
			PickerHeight:               32,
			PickerHeightRow:            32,
			PickerInset:                11,
			PickerWidthMin:             160,
			PinnedTileMinHeight:        154,
			PlacardActionHeight:        32,
			PlacardActionInset:         13,
			PlacardBlade:               2,
			PlacardBottom:              12,
			PlacardHeight:              48,
			PlacardInset:               16,
			PlacardOvershoot:           2,
			PlacardRise:                8,
			PlacardStackCount:          3,
			PlacardStackGap:            8,
			PlacardSwellRatio:          0.26,
			PlacardTrailingInset:       8,
			PlacardWidthMax:            600,
			PlaqueGap:                  8,
			PlaqueGapSmall:             8,
			PlaqueHeight:               32,
			PlaqueHeightSmall:          28,
			PlaqueIcon:                 16,
			PlaqueIconSmall:            16,
			PlaqueInset:                12,
			PlaqueInsetSmall:           11,
			PlaqueWidthMin:             0,
			PopoverAnchorGap:           4,
			PopoverEnterTravel:         6,
			PopoverExitTravel:          4,
			ProgressGap:                0,
			ProgressStop:               0,
			RailBottomColumns:          5,
			RailBottomHeight:           64,
			RailDestinationCompact:     48,
			RailDestinationExpanded:    64,
			RailDestinationIcon:        20,
			RailDestinationMedium:      56,
			RailExpanded:               88,
			RailHomeExpanded:           56,
			RailHomeMedium:             48,
			RailHomeTop:                16,
			RailItemBottomInset:        16,
			RailItemLabelGap:           4,
			RailMarkHeight:             0,
			RailMarkWidth:              0,
			RailMedium:                 72,
			RailNewYExpanded:           168,
			RailNewYMedium:             152,
			RailStartExpanded:          96,
			RailStartMedium:            88,
			RailTileGap:                4,
			RowControlGap:              16,
			RowDivider:                 0,
			RowHeight:                  68,
			RowHeightTall:              68,
			RowInset:                   16,
			RowListGap:                 4,
			RowListWheelNotch:          120,
			RowPadding:                 8,
			ScrollThumb:                6,
			ScrollThumbInset:           2,
			ScrollThumbMin:             32,
			SearchClear:                32,
			SearchClearInset:           2,
			SearchHeight:               32,
			SearchIcon:                 16,
			SearchIconInset:            10,
			SearchLeading:              36,
			SearchWidth:                280,
			SectionIndexGap:            34,
			SectionIndexInset:          13,
			SectionIndexRow:            48,
			SectionIndexRowGap:         4,
			SectionIndexWidth:          200,
			SectionInset:               0,
			SegmentGap:                 0,
			SegmentHeight:              32,
			SegmentHeightRow:           32,
			SegmentInset:               3,
			SegmentLabelInset:          11,
			SettingsChoiceMin:          240,
			SettingsControlMax:         320,
			SettingsDetailGap:          2,
			SettingsExpandedMax:        994,
			SettingsFieldMax:           420,
			SettingsInsetSide:          36,
			SettingsInsetVertical:      34,
			SettingsMediumMax:          760,
			SettingsRowGap:             4,
			SettingsTextMeasureMax:     720,
			SkeletonBarGap:             8,
			SkeletonBarHeight:          8,
			SkeletonBarLongFraction:    0.6,
			SkeletonBarShortFraction:   0.35,
			SkeletonInset:              16,
			SlabBelow:                  24,
			SlabInset:                  16,
			SlabTitleGap:               8,
			SliderGap:                  0,
			SliderHandleHeight:         20,
			SliderHandlePress:          20,
			SliderHandleWidth:          20,
			SliderHeight:               32,
			SliderInnerCorner:          0,
			SliderKeyboardStep:         0.05,
			SliderKnobInner:            12,
			SliderStop:                 0,
			SliderTrack:                4,
			SliderWidth:                200,
			SplitPlaqueGap:             1,
			SplitPlaqueMoreWidth:       32,
			StepperGap:                 8,
			StepperUnitGap:             4,
			Swatch:                     32,
			TabletHeight:               56,
			TabletHeightCompact:        48,
			TabletInsetLeft:            16,
			TabletInsetRight:           12,
			TabletMark:                 32,
			TabletMarkGap:              13,
			TabletProgress:             2,
			TabletTrailingMin:          72,
			TabsBaseline:               1,
			TabsBlade:                  3,
			TabsHeight:                 40,
			TabsLabelExtra:             24,
			TabsMaxCount:               5,
			TextFieldDefaultWidth:      240,
			TextFieldHeight:            32,
			TextFieldHeightRow:         32,
			TextFieldHelpGap:           4,
			TextFieldHelpInset:         0,
			TextFieldInset:             11,
			TextFieldInsetRow:          11,
			TextFieldLabelGap:          4,
			TextFieldLine:              1,
			TextFieldLineFocus:         2,
			TextFieldSecretAction:      32,
			TextFieldSecretInset:       2,
			TextFieldStroke:            1,
			TextFieldStrokeFocus:       1,
			ToggleCheck:                0,
			ToggleHalo:                 0,
			ToggleHeight:               20,
			ToggleInset:                4,
			ToggleKnob:                 12,
			ToggleKnobOn:               12,
			ToggleKnobPress:            14,
			ToggleLabelGap:             12,
			ToggleStroke:               1,
			ToggleWidth:                40,
			TooltipAnchorGap:           4,
			TooltipPaddingHorizontal:   9,
			TooltipPaddingVertical:     6,
			TooltipTravel:              8,
			TooltipWidthMax:            320,
			WakeReach:                  120,
			WakeSwell:                  7,
			WindowDefaultHeight:        800,
			WindowDefaultWidth:         1280,
			WindowMinHeight:            520,
			WindowMinWidth:             640,
			WorkContentInset:           34,
			WorkPaneRise:               8,
			WorkingFlakeCount:          3,
			WorkingFlakeGapRatio:       0.1,
			WorkingFlakeHeightRatio:    0.5,
			WorkingFlakeWidthRatio:     0.2,
			WorkingStroke:              3,
		},
		Spring: Springs{
			Mark: Spring{0, 0},
			Move: Spring{0, 0},
		},
		Type: Types{
			Body:     TypeStyle{"sans", 400, 14, 20},
			Caption:  TypeStyle{"sans", 400, 12, 16},
			Detail:   TypeStyle{"sans", 400, 12, 16},
			Group:    TypeStyle{"sans", 500, 14, 20},
			Label:    TypeStyle{"sans", 400, 14, 20},
			Mono:     TypeStyle{"mono", 400, 11, 16},
			MonoSm:   TypeStyle{"mono", 400, 10, 16},
			Name:     TypeStyle{"sans", 700, 40, 52},
			Proof:    TypeStyle{"sans", 400, 14, 20},
			Row:      TypeStyle{"sans", 400, 14, 20},
			Section:  TypeStyle{"sans", 700, 20, 28},
			Sentence: TypeStyle{"sans", 700, 28, 36},
			Title:    TypeStyle{"sans", 500, 14, 20},
		},
	},
}

// Colours is Ryoku's own palette as Material roles, by mode.
var Colours = map[string]map[string]string{
	"dark": {
		"error":                   "#eb596c",
		"errorContainer":          "#7d2935",
		"errorInk":                "#ed5a6d",
		"inverseOnSurface":        "#585451",
		"inversePrimary":          "#8f4c33",
		"inverseSurface":          "#fff8f4",
		"onError":                 "#000000",
		"onErrorContainer":        "#ffdadb",
		"onPrimary":               "#000000",
		"onPrimaryContainer":      "#ffdbcf",
		"onSecondary":             "#442a21",
		"onSecondaryContainer":    "#ffdbcf",
		"onSurface":               "#ece4dd",
		"onSurfaceVariant":        "#b1aaa3",
		"onTertiary":              "#393005",
		"onTertiaryContainer":     "#f2e2a7",
		"onTonalBlue":             "#04409f",
		"onTonalBlueVariant":      "#004d68",
		"onTonalCyan":             "#004e5d",
		"onTonalGreen":            "#00522c",
		"onTonalGrey":             "#474747",
		"onTonalOrange":           "#753403",
		"onTonalPink":             "#8d0053",
		"onTonalPurple":           "#5629a4",
		"onTonalRed":              "#8a1a16",
		"onTonalYellow":           "#6d3a01",
		"outline":                 "#7a746f",
		"outlineVariant":          "#4c4742",
		"primary":                 "#ce5e32",
		"primaryContainer":        "#72351e",
		"primaryInk":              "#df6b3e",
		"secondary":               "#e7bdb0",
		"secondaryContainer":      "#5d4036",
		"surface":                 "#100e0c",
		"surfaceBright":           "#2f2c27",
		"surfaceContainer":        "#1c1916",
		"surfaceContainerHigh":    "#221f1b",
		"surfaceContainerHighest": "#292521",
		"surfaceContainerLow":     "#151310",
		"surfaceContainerLowest":  "#000000",
		"surfaceDim":              "#100e0c",
		"tertiary":                "#d5c68e",
		"tertiaryContainer":       "#50461a",
		"tonalBlue":               "#a1c9ff",
		"tonalBlueVariant":        "#67d4ff",
		"tonalCyan":               "#60d5f3",
		"tonalGreen":              "#80da88",
		"tonalGrey":               "#c7c7c7",
		"tonalOrange":             "#ffb683",
		"tonalPink":               "#ffaee4",
		"tonalPurple":             "#d9bafd",
		"tonalRed":                "#ffb3ae",
		"tonalYellow":             "#fcbd00",
	},
	"darkHigh": {
		"error":                   "#ed5a6d",
		"errorContainer":          "#ffadb2",
		"errorInk":                "#ff919a",
		"inverseOnSurface":        "#000000",
		"inversePrimary":          "#73371f",
		"inverseSurface":          "#fff8f4",
		"onError":                 "#000000",
		"onErrorContainer":        "#210004",
		"onPrimary":               "#000000",
		"onPrimaryContainer":      "#1c0400",
		"onSecondary":             "#000000",
		"onSecondaryContainer":    "#190602",
		"onSurface":               "#ffffff",
		"onSurfaceVariant":        "#ece4dd",
		"onTertiary":              "#000000",
		"onTertiaryContainer":     "#0f0b00",
		"onTonalBlue":             "#04409f",
		"onTonalBlueVariant":      "#004d68",
		"onTonalCyan":             "#004e5d",
		"onTonalGreen":            "#00522c",
		"onTonalGrey":             "#474747",
		"onTonalOrange":           "#753403",
		"onTonalPink":             "#8d0053",
		"onTonalPurple":           "#5629a4",
		"onTonalRed":              "#8a1a16",
		"onTonalYellow":           "#6d3a01",
		"outline":                 "#bfb8b1",
		"outlineVariant":          "#a9a39c",
		"primary":                 "#df6b3e",
		"primaryContainer":        "#ffaf93",
		"primaryInk":              "#ff956e",
		"secondary":               "#ffece6",
		"secondaryContainer":      "#e3baac",
		"surface":                 "#100e0c",
		"surfaceBright":           "#2f2c27",
		"surfaceContainer":        "#1c1916",
		"surfaceContainerHigh":    "#221f1b",
		"surfaceContainerHighest": "#292521",
		"surfaceContainerLow":     "#151310",
		"surfaceContainerLowest":  "#000000",
		"surfaceDim":              "#100e0c",
		"tertiary":                "#fff0b9",
		"tertiaryContainer":       "#d1c28a",
		"tonalBlue":               "#d0e4ff",
		"tonalBlueVariant":        "#bde9ff",
		"tonalCyan":               "#acedff",
		"tonalGreen":              "#beefbb",
		"tonalGrey":               "#e3e3e3",
		"tonalOrange":             "#ffdcc3",
		"tonalPink":               "#ffd8ef",
		"tonalPurple":             "#eedcfe",
		"tonalRed":                "#ffdadc",
		"tonalYellow":             "#ffe07c",
	},
	"light": {
		"error":                   "#ba334a",
		"errorContainer":          "#ffdadb",
		"errorInk":                "#b73148",
		"inverseOnSurface":        "#a19c98",
		"inversePrimary":          "#ffb59b",
		"inverseSurface":          "#100e0c",
		"onError":                 "#ffffff",
		"onErrorContainer":        "#7d2935",
		"onPrimary":               "#000000",
		"onPrimaryContainer":      "#72351e",
		"onSecondary":             "#ffffff",
		"onSecondaryContainer":    "#5d4036",
		"onSurface":               "#36322d",
		"onSurfaceVariant":        "#635e59",
		"onTertiary":              "#ffffff",
		"onTertiaryContainer":     "#50461a",
		"onTonalBlue":             "#04409f",
		"onTonalBlueVariant":      "#004d68",
		"onTonalCyan":             "#004e5d",
		"onTonalGreen":            "#00522c",
		"onTonalGrey":             "#474747",
		"onTonalOrange":           "#753403",
		"onTonalPink":             "#8d0053",
		"onTonalPurple":           "#5629a4",
		"onTonalRed":              "#8a1a16",
		"onTonalYellow":           "#6d3a01",
		"outline":                 "#7f7a74",
		"outlineVariant":          "#b8b1aa",
		"primary":                 "#ce5e32",
		"primaryContainer":        "#ffdbcf",
		"primaryInk":              "#aa441a",
		"secondary":               "#77574c",
		"secondaryContainer":      "#ffdbcf",
		"surface":                 "#fff8f4",
		"surfaceBright":           "#fff8f4",
		"surfaceContainer":        "#f4ede6",
		"surfaceContainerHigh":    "#eee7e0",
		"surfaceContainerHighest": "#e9e1da",
		"surfaceContainerLow":     "#f9f2ed",
		"surfaceContainerLowest":  "#ffffff",
		"surfaceDim":              "#e0d9d2",
		"tertiary":                "#695e2f",
		"tertiaryContainer":       "#f2e2a7",
		"tonalBlue":               "#d0e4ff",
		"tonalBlueVariant":        "#bde9ff",
		"tonalCyan":               "#acedff",
		"tonalGreen":              "#beefbb",
		"tonalGrey":               "#e3e3e3",
		"tonalOrange":             "#ffdcc3",
		"tonalPink":               "#ffd8ef",
		"tonalPurple":             "#eedcfe",
		"tonalRed":                "#ffdadc",
		"tonalYellow":             "#ffe07c",
	},
	"lightHigh": {
		"error":                   "#b73148",
		"errorContainer":          "#802c37",
		"errorInk":                "#900f2e",
		"inverseOnSurface":        "#ffffff",
		"inversePrimary":          "#ffb59b",
		"inverseSurface":          "#100e0c",
		"onError":                 "#ffffff",
		"onErrorContainer":        "#ffffff",
		"onPrimary":               "#ffffff",
		"onPrimaryContainer":      "#ffffff",
		"onSecondary":             "#ffffff",
		"onSecondaryContainer":    "#ffffff",
		"onSurface":               "#000000",
		"onSurfaceVariant":        "#27231f",
		"onTertiary":              "#ffffff",
		"onTertiaryContainer":     "#ffffff",
		"onTonalBlue":             "#04409f",
		"onTonalBlueVariant":      "#004d68",
		"onTonalCyan":             "#004e5d",
		"onTonalGreen":            "#00522c",
		"onTonalGrey":             "#474747",
		"onTonalOrange":           "#753403",
		"onTonalPink":             "#8d0053",
		"onTonalPurple":           "#5629a4",
		"onTonalRed":              "#8a1a16",
		"onTonalYellow":           "#6d3a01",
		"outline":                 "#46423d",
		"outlineVariant":          "#56514c",
		"primary":                 "#aa441a",
		"primaryContainer":        "#753820",
		"primaryInk":              "#832900",
		"secondary":               "#3f261d",
		"secondaryContainer":      "#604238",
		"surface":                 "#fff8f4",
		"surfaceBright":           "#fff8f4",
		"surfaceContainer":        "#f4ede6",
		"surfaceContainerHigh":    "#eee7e0",
		"surfaceContainerHighest": "#e9e1da",
		"surfaceContainerLow":     "#f9f2ed",
		"surfaceContainerLowest":  "#ffffff",
		"surfaceDim":              "#e0d9d2",
		"tertiary":                "#342c02",
		"tertiaryContainer":       "#53491c",
		"tonalBlue":               "#d0e4ff",
		"tonalBlueVariant":        "#bde9ff",
		"tonalCyan":               "#acedff",
		"tonalGreen":              "#beefbb",
		"tonalGrey":               "#e3e3e3",
		"tonalOrange":             "#ffdcc3",
		"tonalPink":               "#ffd8ef",
		"tonalPurple":             "#eedcfe",
		"tonalRed":                "#ffdadc",
		"tonalYellow":             "#ffe07c",
	},
}

// EditionColours is what an edition's accent changes in Colours, by "edition mode".
var EditionColours = map[string]map[string]string{
	"fedora dark": {
		"inversePrimary":       "#28638a",
		"onPrimaryContainer":   "#cae6ff",
		"onSecondary":          "#22323f",
		"onSecondaryContainer": "#d3e5f6",
		"onTertiary":           "#362b4a",
		"onTertiaryContainer":  "#ebdcff",
		"primary":              "#6ea5cf",
		"primaryContainer":     "#004b70",
		"primaryInk":           "#6ea5cf",
		"secondary":            "#b7c9d9",
		"secondaryContainer":   "#384956",
		"tertiary":             "#cfc0e8",
		"tertiaryContainer":    "#4d4162",
	},
	"fedora darkHigh": {
		"inversePrimary":       "#004c72",
		"onPrimaryContainer":   "#000d17",
		"onSecondary":          "#000000",
		"onSecondaryContainer": "#000d17",
		"onTertiary":           "#000000",
		"onTertiaryContainer":  "#100523",
		"primary":              "#6ea5cf",
		"primaryContainer":     "#92c9f4",
		"primaryInk":           "#80b7e2",
		"secondary":            "#e5f1ff",
		"secondaryContainer":   "#b4c5d5",
		"tertiary":             "#f6ecff",
		"tertiaryContainer":    "#cbbce4",
	},
	"fedora light": {
		"inversePrimary":       "#96ccf8",
		"onPrimaryContainer":   "#004b70",
		"onSecondary":          "#ffffff",
		"onSecondaryContainer": "#384956",
		"onTertiary":           "#ffffff",
		"onTertiaryContainer":  "#4d4162",
		"primary":              "#4e86ae",
		"primaryContainer":     "#cae6ff",
		"primaryInk":           "#2e6990",
		"secondary":            "#50606e",
		"secondaryContainer":   "#d3e5f6",
		"tertiary":             "#65587b",
		"tertiaryContainer":    "#ebdcff",
	},
	"fedora lightHigh": {
		"inversePrimary":       "#96ccf8",
		"onPrimaryContainer":   "#ffffff",
		"onSecondary":          "#ffffff",
		"onSecondaryContainer": "#ffffff",
		"onTertiary":           "#ffffff",
		"onTertiaryContainer":  "#ffffff",
		"primary":              "#2e6990",
		"primaryContainer":     "#034e73",
		"primaryInk":           "#004c72",
		"secondary":            "#1e2e3b",
		"secondaryContainer":   "#3b4b59",
		"tertiary":             "#312646",
		"tertiaryContainer":    "#4f4365",
	},
	"nixos dark": {
		"inversePrimary":       "#535a92",
		"onPrimaryContainer":   "#dfe0ff",
		"onSecondary":          "#2d2f42",
		"onSecondaryContainer": "#e0e1f9",
		"onTertiary":           "#45263d",
		"onTertiaryContainer":  "#ffd7f0",
		"primary":              "#9299d3",
		"primaryContainer":     "#3b4279",
		"primaryInk":           "#9299d3",
		"secondary":            "#c4c5dd",
		"secondaryContainer":   "#434559",
		"tertiary":             "#e6bad7",
		"tertiaryContainer":    "#5d3c54",
	},
	"nixos darkHigh": {
		"inversePrimary":       "#3c447a",
		"onPrimaryContainer":   "#000435",
		"onSecondary":          "#000000",
		"onSecondaryContainer": "#080a1b",
		"onTertiary":           "#000000",
		"onTertiaryContainer":  "#1a0316",
		"primary":              "#9299d3",
		"primaryContainer":     "#b7befd",
		"primaryInk":           "#a6ade8",
		"secondary":            "#efeeff",
		"secondaryContainer":   "#c0c1d9",
		"tertiary":             "#ffebf5",
		"tertiaryContainer":    "#e2b6d3",
	},
	"nixos light": {
		"inversePrimary":       "#bcc3ff",
		"onPrimaryContainer":   "#3b4279",
		"onSecondary":          "#ffffff",
		"onSecondaryContainer": "#434559",
		"onTertiary":           "#ffffff",
		"onTertiaryContainer":  "#5d3c54",
		"primary":              "#767db5",
		"primaryContainer":     "#dfe0ff",
		"primaryInk":           "#596096",
		"secondary":            "#5b5d72",
		"secondaryContainer":   "#e0e1f9",
		"tertiary":             "#77536c",
		"tertiaryContainer":    "#ffd7f0",
	},
	"nixos lightHigh": {
		"inversePrimary":       "#bcc3ff",
		"onPrimaryContainer":   "#ffffff",
		"onSecondary":          "#ffffff",
		"onSecondaryContainer": "#ffffff",
		"onTertiary":           "#ffffff",
		"onTertiaryContainer":  "#ffffff",
		"primary":              "#596096",
		"primaryContainer":     "#3d457b",
		"primaryInk":           "#3d4478",
		"secondary":            "#292b3d",
		"secondaryContainer":   "#46485c",
		"tertiary":             "#402238",
		"tertiaryContainer":    "#603f56",
	},
	"void dark": {
		"inversePrimary":       "#246a4b",
		"onPrimaryContainer":   "#abf2ca",
		"onSecondary":          "#203529",
		"onSecondaryContainer": "#d0e8d8",
		"onTertiary":           "#053542",
		"onTertiaryContainer":  "#c0e9fa",
		"primary":              "#6daf8c",
		"primaryContainer":     "#005235",
		"primaryInk":           "#6daf8c",
		"secondary":            "#b4ccbc",
		"secondaryContainer":   "#364b3f",
		"tertiary":             "#a4cddd",
		"tertiaryContainer":    "#234c5a",
	},
	"void darkHigh": {
		"inversePrimary":       "#005336",
		"onPrimaryContainer":   "#000e06",
		"onSecondary":          "#000000",
		"onSecondaryContainer": "#000e06",
		"onTertiary":           "#000000",
		"onTertiaryContainer":  "#000d13",
		"primary":              "#6daf8c",
		"primaryContainer":     "#8bd1ab",
		"primaryInk":           "#7cbf9b",
		"secondary":            "#ddf6e5",
		"secondaryContainer":   "#b0c8b8",
		"tertiary":             "#dbf4ff",
		"tertiaryContainer":    "#a0c9d9",
	},
	"void light": {
		"inversePrimary":       "#8fd5af",
		"onPrimaryContainer":   "#005235",
		"onSecondary":          "#ffffff",
		"onSecondaryContainer": "#364b3f",
		"onTertiary":           "#ffffff",
		"onTertiaryContainer":  "#234c5a",
		"primary":              "#4c8d6c",
		"primaryContainer":     "#abf2ca",
		"primaryInk":           "#2e7051",
		"secondary":            "#4d6356",
		"secondaryContainer":   "#d0e8d8",
		"tertiary":             "#3c6472",
		"tertiaryContainer":    "#c0e9fa",
	},
	"void lightHigh": {
		"inversePrimary":       "#8fd5af",
		"onPrimaryContainer":   "#ffffff",
		"onSecondary":          "#ffffff",
		"onSecondaryContainer": "#ffffff",
		"onTertiary":           "#ffffff",
		"onTertiaryContainer":  "#ffffff",
		"primary":              "#2e7051",
		"primaryContainer":     "#025437",
		"primaryInk":           "#065336",
		"secondary":            "#1c3025",
		"secondaryContainer":   "#384e41",
		"tertiary":             "#00313e",
		"tertiaryContainer":    "#264e5c",
	},
}
