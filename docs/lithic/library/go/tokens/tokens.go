// Written by go run ./cmd/lithic-tokens from tokens.json. Do not edit by hand.
package tokens

import "time"

type Type struct {
	Family string
	Weight int
	Size   float32
	Line   float32
}

const (
	SpaceS1 = 4
	SpaceS2 = 8
	SpaceS3 = 13
	SpaceS4 = 21
	SpaceS5 = 34
	SpaceS6 = 55
)

const (
	CutLarge       = 8
	CutMenu        = 8
	CutMid         = 8
	CutNotch       = 12
	CutOverlay     = 8
	CutPlacard     = 8
	CutSegment     = 5
	CutSmall       = 8
	CutToggleKnob  = 2
	CutToggleTrack = 4
	CutToken       = 3
	CutTooltip     = 4
)

const (
	BreakpointExpanded = 1280
	BreakpointMedium   = 760
)

const (
	SizeBadgeDot                   = 6
	SizeBladeIndeterminateFraction = 0.25
	SizeBladeMarker                = 2
	SizeBladeMeterAlertAt          = 0.9
	SizeBladeTrack                 = 6
	SizeBoardColumnsAt             = 860
	SizeBoardMax                   = 1240
	SizeBrandCutRatio              = 0.22
	SizeBrandMark                  = 40
	SizeBrandMarkCompact           = 21
	SizeBrandOctagonApothemRatio   = 0.28
	SizeBrandOutline               = 1.5
	SizeBrandPointRatio            = 0.045
	SizeBrandPointerFarRatio       = 0.31
	SizeBrandPointerMidRatio       = 0.14
	SizeBrandPointerNearRatio      = 0.06
	SizeCardInset                  = 21
	SizeCardPressRatio             = 0.97
	SizeCatalogueDialogWidth       = 720
	SizeCatalogueGridGap           = 4
	SizeCatalogueTileHeight        = 128
	SizeCatalogueTileWidthMax      = 260
	SizeCatalogueTileWidthMin      = 200
	SizeChartBaseline              = 1
	SizeChartHatchGap              = 6
	SizeChartHatchLine             = 1
	SizeChartLine                  = 1.5
	SizeChartTick                  = 4
	SizeControlPressCutGrow        = 2
	SizeControlPressSink           = 0
	SizeDesignPreviewRatio         = 1.6
	SizeDialogActionGap            = 8
	SizeDialogActionsGap           = 34
	SizeDialogConfirmFieldGap      = 21
	SizeDialogEnterTravel          = 13
	SizeDialogExitTravel           = 8
	SizeDialogMargin               = 16
	SizeDialogPadding              = 34
	SizeDialogScaleRatio           = 1
	SizeDialogTitleGap             = 21
	SizeDialogWidth                = 520
	SizeDraftAsideBelow            = 600
	SizeDraftAsideFraction         = 0.36
	SizeDraftAsideMax              = 400
	SizeDraftAsideMin              = 300
	SizeDraftFormMax               = 600
	SizeDraftWideAt                = 820
	SizeDrawerCrest                = 9
	SizeDropdownCrest              = 9
	SizeEdgeLight                  = 190
	SizeEdgeLightLine              = 1.5
	SizeEmptyBodyMax               = 420
	SizeEmptyFrame                 = 72
	SizeEmptyIcon                  = 30
	SizeFactsLabelWidth            = 140
	SizeFactsRowHeight             = 44
	SizeFilterCheck                = 0
	SizeFilterCountGap             = 6
	SizeFilterGap                  = 4
	SizeFilterHeight               = 32
	SizeFilterInset                = 13
	SizeFilterStroke               = 0
	SizeFlakeHeightRatio           = 0.7
	SizeFlakeNominal               = 9
	SizeFlakeOutline               = 1.5
	SizeFlakeWidthRatio            = 1.4
	SizeFocusCutGrow               = 2
	SizeFocusRingGap               = 2
	SizeFocusRingWidth             = 2
	SizeGroupHeaderBottom          = 6
	SizeGroupHeaderLeft            = 6
	SizeGroupHeaderRight           = 4
	SizeGroupHeaderTop             = 14
	SizeHairline                   = 1
	SizeHeaderActionsGap           = 21
	SizeHeaderBottom               = 26
	SizeHeaderContentGap           = 21
	SizeHeaderMark                 = 44
	SizeHeaderMarkGap              = 13
	SizeHeaderMarksGap             = 4
	SizeHeaderNameCompactAt        = 640
	SizeHeaderNoteGap              = 4
	SizeHeaderProofGap             = 8
	SizeHeaderSide                 = 36
	SizeHeaderTop                  = 30
	SizeIconHoverRatio             = 1.1
	SizeIconPlaque                 = 40
	SizeIconPlaqueIcon             = 20
	SizeIconPlaqueIconSmall        = 18
	SizeIconPlaqueSmall            = 32
	SizeIconPressRatio             = 0.86
	SizeLift                       = 4
	SizeListExpanded               = 384
	SizeListInset                  = 10
	SizeListMedium                 = 320
	SizeMenuDividerInset           = 8
	SizeMenuIcon                   = 20
	SizeMenuIconGap                = 12
	SizeMenuInset                  = 16
	SizeMenuItem                   = 40
	SizeMenuItemGap                = 0
	SizeMenuItemInset              = 4
	SizeMenuPaddingVertical        = 6
	SizeMenuShortcutGap            = 13
	SizeMenuVisibleItemsCount      = 10.5
	SizeMenuWidthMax               = 360
	SizeMenuWidthMin               = 220
	SizeMorphBow                   = 9
	SizeNavBar                     = 0
	SizeNavGap                     = 12
	SizeNavHeight                  = 40
	SizeNavHeightTop               = 52
	SizeNavIcon                    = 20
	SizeNavInset                   = 12
	SizeNavPlaque                  = 36
	SizeNavPlaqueIcon              = 20
	SizeNewPlaqueHeight            = 52
	SizeNewPlaqueHeightCompact     = 40
	SizeNewPlaqueIcon              = 21
	SizeNewPlaqueIconCompact       = 20
	SizeNewPlaqueLabelGap          = 2
	SizeNewPlaqueWidth             = 62
	SizeNewPlaqueWidthCompact      = 48
	SizeOpenScaleRatio             = 1
	SizePaneBodyGap                = 8
	SizePaneDecorStrip             = 32
	SizePaneGap                    = 8
	SizePaneRightWeb               = 10
	SizePaneTop                    = 10
	SizePickerArrow                = 20
	SizePickerArrowGap             = 10
	SizePickerHeight               = 44
	SizePickerHeightRow            = 44
	SizePickerInset                = 14
	SizePickerWidthMin             = 160
	SizePictureZoomRatio           = 1.045
	SizePinnedTileMinHeight        = 154
	SizePlacardActionHeight        = 32
	SizePlacardActionInset         = 13
	SizePlacardBlade               = 2
	SizePlacardBottom              = 24
	SizePlacardHeight              = 48
	SizePlacardInset               = 16
	SizePlacardOvershoot           = 2
	SizePlacardRise                = 8
	SizePlacardStackCount          = 3
	SizePlacardStackGap            = 8
	SizePlacardSwellRatio          = 0.26
	SizePlacardTrailingInset       = 8
	SizePlacardWidthMax            = 560
	SizePlaqueGap                  = 8
	SizePlaqueGapSmall             = 6
	SizePlaqueHeight               = 40
	SizePlaqueHeightSmall          = 32
	SizePlaqueIcon                 = 19
	SizePlaqueIconSmall            = 17
	SizePlaqueInset                = 18
	SizePlaqueInsetSmall           = 13
	SizePlaqueWidthMin             = 0
	SizePopoverAnchorGap           = 8
	SizePopoverEnterTravel         = 6
	SizePopoverExitTravel          = 4
	SizeProgressGap                = 0
	SizeProgressStop               = 0
	SizeRailBottomColumns          = 5
	SizeRailBottomHeight           = 64
	SizeRailDestinationCompact     = 48
	SizeRailDestinationExpanded    = 64
	SizeRailDestinationIcon        = 21
	SizeRailDestinationMedium      = 56
	SizeRailExpanded               = 88
	SizeRailHomeExpanded           = 56
	SizeRailHomeMedium             = 48
	SizeRailHomeTop                = 16
	SizeRailItemBottomInset        = 16
	SizeRailItemLabelGap           = 5
	SizeRailMarkHeight             = 0
	SizeRailMarkWidth              = 0
	SizeRailMedium                 = 72
	SizeRailNewYExpanded           = 168
	SizeRailNewYMedium             = 152
	SizeRailStartExpanded          = 96
	SizeRailStartMedium            = 88
	SizeRailTileGap                = 8
	SizeRowControlGap              = 21
	SizeRowDivider                 = 1
	SizeRowHeight                  = 44
	SizeRowHeightTall              = 44
	SizeRowInset                   = 8
	SizeRowListGap                 = 4
	SizeRowListWheelNotch          = 120
	SizeRowPadding                 = 4
	SizeScrollThumb                = 3
	SizeScrollThumbInset           = 0
	SizeScrollThumbMin             = 12
	SizeSearchClear                = 32
	SizeSearchClearInset           = 6
	SizeSearchHeight               = 44
	SizeSearchIcon                 = 20
	SizeSearchIconInset            = 14
	SizeSearchLeading              = 42
	SizeSearchWidth                = 280
	SizeSectionIndexGap            = 34
	SizeSectionIndexInset          = 13
	SizeSectionIndexRow            = 48
	SizeSectionIndexRowGap         = 4
	SizeSectionIndexWidth          = 200
	SizeSectionInset               = 0
	SizeSegmentGap                 = 2
	SizeSegmentHeight              = 32
	SizeSegmentHeightRow           = 32
	SizeSegmentInset               = 0
	SizeSegmentLabelInset          = 13
	SizeSettingsChoiceMin          = 240
	SizeSettingsControlMax         = 320
	SizeSettingsDetailGap          = 2
	SizeSettingsExpandedMax        = 994
	SizeSettingsFieldMax           = 420
	SizeSettingsInsetSide          = 36
	SizeSettingsInsetVertical      = 34
	SizeSettingsMediumMax          = 760
	SizeSettingsRowGap             = 13
	SizeSettingsTextMeasureMax     = 720
	SizeSkeletonBarGap             = 8
	SizeSkeletonBarHeight          = 8
	SizeSkeletonBarLongFraction    = 0.6
	SizeSkeletonBarShortFraction   = 0.35
	SizeSkeletonInset              = 16
	SizeSlabBelow                  = 21
	SizeSlabInset                  = 21
	SizeSlabTitleGap               = 13
	SizeSliderGap                  = 0
	SizeSliderHandleHeight         = 20
	SizeSliderHandlePress          = 8
	SizeSliderHandleWidth          = 8
	SizeSliderHeight               = 32
	SizeSliderInnerCorner          = 0
	SizeSliderKeyboardStep         = 0.05
	SizeSliderKnobInner            = 0
	SizeSliderStop                 = 0
	SizeSliderTrack                = 6
	SizeSliderWidth                = 160
	SizeSplitPlaqueGap             = 2
	SizeSplitPlaqueMoreWidth       = 40
	SizeStepperGap                 = 8
	SizeStepperUnitGap             = 4
	SizeSwatch                     = 44
	SizeTabletHeight               = 56
	SizeTabletHeightCompact        = 48
	SizeTabletInsetLeft            = 16
	SizeTabletInsetRight           = 12
	SizeTabletMark                 = 32
	SizeTabletMarkGap              = 13
	SizeTabletProgress             = 2
	SizeTabletTrailingMin          = 72
	SizeTabsBaseline               = 1
	SizeTabsBlade                  = 3
	SizeTabsHeight                 = 44
	SizeTabsLabelExtra             = 24
	SizeTabsMaxCount               = 5
	SizeTextFieldDefaultWidth      = 240
	SizeTextFieldHeight            = 44
	SizeTextFieldHeightRow         = 44
	SizeTextFieldHelpGap           = 4
	SizeTextFieldHelpInset         = 0
	SizeTextFieldInset             = 14
	SizeTextFieldInsetRow          = 14
	SizeTextFieldLabelGap          = 4
	SizeTextFieldLine              = 0
	SizeTextFieldLineFocus         = 0
	SizeTextFieldSecretAction      = 32
	SizeTextFieldSecretInset       = 6
	SizeTextFieldStroke            = 1
	SizeTextFieldStrokeFocus       = 1
	SizeToggleCheck                = 0
	SizeToggleHalo                 = 0
	SizeToggleHeight               = 22
	SizeToggleInset                = 4
	SizeToggleKnob                 = 14
	SizeToggleKnobOn               = 14
	SizeToggleKnobPress            = 14
	SizeToggleLabelGap             = 8
	SizeToggleStroke               = 1
	SizeToggleWidth                = 40
	SizeTooltipAnchorGap           = 8
	SizeTooltipPaddingHorizontal   = 8
	SizeTooltipPaddingVertical     = 6
	SizeTooltipTravel              = 8
	SizeTooltipWidthMax            = 320
	SizeWakeReach                  = 120
	SizeWakeSwell                  = 7
	SizeWindowDefaultHeight        = 800
	SizeWindowDefaultWidth         = 1280
	SizeWindowMinHeight            = 520
	SizeWindowMinWidth             = 640
	SizeWorkContentInset           = 34
	SizeWorkPaneRise               = 13
	SizeWorkingFlakeCount          = 3
	SizeWorkingFlakeGapRatio       = 0.1
	SizeWorkingFlakeHeightRatio    = 0.5
	SizeWorkingFlakeWidthRatio     = 0.2
	SizeWorkingStroke              = 0
)

const (
	MotionBladeFlex     time.Duration = 280 * time.Millisecond
	MotionCountUp       time.Duration = 640 * time.Millisecond
	MotionDialogIn      time.Duration = 400 * time.Millisecond
	MotionDialogOut     time.Duration = 160 * time.Millisecond
	MotionDrawerIn      time.Duration = 480 * time.Millisecond
	MotionDrawerOut     time.Duration = 400 * time.Millisecond
	MotionDropdownIn    time.Duration = 400 * time.Millisecond
	MotionDropdownOut   time.Duration = 300 * time.Millisecond
	MotionEffects       time.Duration = 160 * time.Millisecond
	MotionEffectsFast   time.Duration = 120 * time.Millisecond
	MotionEffectsSlow   time.Duration = 320 * time.Millisecond
	MotionField         time.Duration = 320 * time.Millisecond
	MotionFocusIn       time.Duration = 120 * time.Millisecond
	MotionFocusOut      time.Duration = 100 * time.Millisecond
	MotionGlide         time.Duration = 570 * time.Millisecond
	MotionGlideMax      time.Duration = 570 * time.Millisecond
	MotionHighlight     time.Duration = 1600 * time.Millisecond
	MotionHoverIn       time.Duration = 130 * time.Millisecond
	MotionHoverOut      time.Duration = 130 * time.Millisecond
	MotionMenuIn        time.Duration = 160 * time.Millisecond
	MotionMenuOut       time.Duration = 100 * time.Millisecond
	MotionMorph         time.Duration = 480 * time.Millisecond
	MotionNavigate      time.Duration = 200 * time.Millisecond
	MotionNotch         time.Duration = 200 * time.Millisecond
	MotionPictureZoom   time.Duration = 500 * time.Millisecond
	MotionPlacardIn     time.Duration = 300 * time.Millisecond
	MotionPlacardLife   time.Duration = 5000 * time.Millisecond
	MotionPlacardOut    time.Duration = 220 * time.Millisecond
	MotionPress         time.Duration = 80 * time.Millisecond
	MotionReveal        time.Duration = 300 * time.Millisecond
	MotionRevealStagger time.Duration = 24 * time.Millisecond
	MotionRippleFade    time.Duration = 0 * time.Millisecond
	MotionRippleGrow    time.Duration = 0 * time.Millisecond
	MotionSeal          time.Duration = 1480 * time.Millisecond
	MotionSelect        time.Duration = 300 * time.Millisecond
	MotionSpatial       time.Duration = 400 * time.Millisecond
	MotionSpatialFast   time.Duration = 300 * time.Millisecond
	MotionSpatialSlow   time.Duration = 480 * time.Millisecond
	MotionSweep         time.Duration = 1280 * time.Millisecond
	MotionSwitchMove    time.Duration = 300 * time.Millisecond
	MotionTooltipDelay  time.Duration = 600 * time.Millisecond
	MotionTooltipIn     time.Duration = 300 * time.Millisecond
	MotionUnfold        time.Duration = 400 * time.Millisecond
	MotionWakeFollow    time.Duration = 75 * time.Millisecond
	MotionWakeSettle    time.Duration = 155 * time.Millisecond
	MotionWheel         time.Duration = 140 * time.Millisecond
	MotionWorking       time.Duration = 900 * time.Millisecond
)

var MotionCurve = [4]float32{0.2, 0, 0, 1}

var MotionCurveClose = [4]float32{0.21, 0.15, 0.18, 1.01}

var MotionCurveMark = [4]float32{0.25, 0.18, 0.2, 1.18}

var MotionCurveMorph = [4]float32{0.21, 0.15, 0.18, 1.01}

var MotionCurveMove = [4]float32{0.21, 0.15, 0.18, 1.01}

var MotionCurveOpen = [4]float32{0.21, 0.15, 0.18, 1.01}

var MotionCurveTint = [4]float32{0.2, 0, 0, 1}

const (
	AlphaContainerDark  float32 = 0.21
	AlphaContainerLight float32 = 0.16
	AlphaDisabled       float32 = 0.5
	AlphaFocusFill      float32 = 0
	AlphaHatch          float32 = 0.3
	AlphaHoverFill      float32 = 0.1
	AlphaHoverInk       float32 = 0.1
	AlphaHoverPlane     float32 = 0.06
	AlphaOnSel2         float32 = 0.2
	AlphaPressFill      float32 = 0
	AlphaPressPlane     float32 = 0.06
	AlphaPressRow       float32 = 0.08
	AlphaScrimDark      float32 = 0.62
	AlphaScrimLight     float32 = 0.45
	AlphaWorkingBase    float32 = 0.55
)

const (
	ContrastMinimum float32 = 4.5
)

var (
	FontIcons = []string{"Material Symbols Sharp"}
	FontMono  = []string{"Martian Mono"}
	FontSans  = []string{"Geologica"}
)

var (
	TypeBody     = Type{Family: "sans", Weight: 400, Size: 14, Line: 20}
	TypeCaption  = Type{Family: "sans", Weight: 400, Size: 12, Line: 16}
	TypeDetail   = Type{Family: "sans", Weight: 400, Size: 13, Line: 18}
	TypeGroup    = Type{Family: "sans", Weight: 500, Size: 12, Line: 16}
	TypeLabel    = Type{Family: "sans", Weight: 500, Size: 13, Line: 16}
	TypeMono     = Type{Family: "mono", Weight: 400, Size: 10, Line: 16}
	TypeMonoSm   = Type{Family: "mono", Weight: 400, Size: 9, Line: 15}
	TypeName     = Type{Family: "sans", Weight: 700, Size: 52, Line: 56}
	TypeProof    = Type{Family: "sans", Weight: 400, Size: 15, Line: 21}
	TypeRow      = Type{Family: "sans", Weight: 500, Size: 15, Line: 20}
	TypeSection  = Type{Family: "sans", Weight: 700, Size: 21, Line: 28}
	TypeSentence = Type{Family: "sans", Weight: 700, Size: 34, Line: 40}
	TypeTitle    = Type{Family: "sans", Weight: 500, Size: 15, Line: 20}
)

var SignatureDark = map[string]string{
	"edge":    "#6d6357",
	"fg":      "#ece2d7",
	"fg2":     "#cac1b6",
	"fg3":     "#a69d93",
	"field":   "#3d352c",
	"gold":    "#ce5e32",
	"goldInk": "#e7774d",
	"ground":  "#0e0a07",
	"jasper":  "#f16b7d",
	"onGold":  "#000000",
	"onSel":   "#000000",
	"onSel2":  "#1a100a",
	"scrim":   "#0000009e",
	"sel":     "#ce5e32",
	"slab":    "#2e2820",
	"stone1":  "#17130e",
	"stone2":  "#211c16",
	"stone3":  "#39322a",
	"stone4":  "#352e26",
	"vein":    "#4a4138",
}

var SignatureDarkHigh = map[string]string{
	"edge":    "#8f8478",
	"fg":      "#faf0e5",
	"fg2":     "#e3d9ce",
	"fg3":     "#c2b9ae",
	"field":   "#3c342b",
	"gold":    "#ce5e32",
	"goldInk": "#ea784c",
	"ground":  "#060402",
	"jasper":  "#fa6777",
	"onGold":  "#000000",
	"onSel":   "#000000",
	"onSel2":  "#1a100a",
	"scrim":   "#0000009e",
	"sel":     "#ce5e32",
	"slab":    "#2a231c",
	"stone1":  "#110c08",
	"stone2":  "#1b1610",
	"stone3":  "#372f27",
	"stone4":  "#312a23",
	"vein":    "#6b6157",
}

var SignatureLight = map[string]string{
	"edge":    "#a59d94",
	"fg":      "#1f1810",
	"fg2":     "#4e463d",
	"fg3":     "#645c53",
	"field":   "#e5e0da",
	"gold":    "#ce5e32",
	"goldInk": "#a33e0e",
	"ground":  "#ece7e2",
	"jasper":  "#ab2944",
	"onGold":  "#000000",
	"onSel":   "#000000",
	"onSel2":  "#1a100a",
	"scrim":   "#00000073",
	"sel":     "#ce5e32",
	"slab":    "#fffdfc",
	"stone1":  "#f1ede8",
	"stone2":  "#f6f2ef",
	"stone3":  "#efeae5",
	"stone4":  "#fffffe",
	"vein":    "#d3ccc5",
}

var SignatureLightHigh = map[string]string{
	"edge":    "#877f76",
	"fg":      "#100a04",
	"fg2":     "#3e362e",
	"fg3":     "#544c43",
	"field":   "#e4dfd9",
	"gold":    "#ce5e32",
	"goldInk": "#983707",
	"ground":  "#ece7e2",
	"jasper":  "#9f1c3c",
	"onGold":  "#000000",
	"onSel":   "#000000",
	"onSel2":  "#1a100a",
	"scrim":   "#00000073",
	"sel":     "#ce5e32",
	"slab":    "#fffdfc",
	"stone1":  "#f1ede8",
	"stone2":  "#f6f2ef",
	"stone3":  "#eeeae5",
	"stone4":  "#fffffe",
	"vein":    "#b0aaa2",
}

var MineralsDark = map[string]string{
	"amber": "#d8ad52",
	"jade":  "#7ab8a0",
	"lapis": "#8aa2d6",
}

var MineralsLight = map[string]string{
	"amber": "#855d00",
	"jade":  "#25715c",
	"lapis": "#3d5f99",
}

var PaletteAccents = map[string]string{
	"gold":   "primary",
	"jasper": "error",
	"scrim":  "scrim",
	"sel":    "primary",
}

var PaletteDye = map[string]string{
	"ground":  "surface",
	"ink":     "onSurface",
	"neutral": "surfaceVariant",
}

var ToneDark = map[string]float64{
	"edge":         0.505,
	"fg":           0.918,
	"fg2":          0.815,
	"fg3":          0.7,
	"field":        0.335,
	"gold":         0.82,
	"goldInk":      0.82,
	"ground":       0.15,
	"jasper":       0.74,
	"mineralField": 0.305,
	"onGold":       0.28,
	"onSel":        0.28,
	"sel":          0.82,
	"slab":         0.28,
	"stone1":       0.189,
	"stone2":       0.23,
	"stone3":       0.322,
	"stone4":       0.306,
	"vein":         0.383,
}

var ToneDarkHigh = map[string]float64{
	"edge":         0.62,
	"fg":           0.96,
	"fg2":          0.89,
	"fg3":          0.79,
	"field":        0.33,
	"gold":         0.88,
	"goldInk":      0.88,
	"ground":       0.11,
	"jasper":       0.78,
	"mineralField": 0.345,
	"onGold":       0.16,
	"onSel":        0.16,
	"sel":          0.88,
	"slab":         0.262,
	"stone1":       0.16,
	"stone2":       0.205,
	"stone3":       0.312,
	"stone4":       0.292,
	"vein":         0.5,
}

var ToneLight = map[string]float64{
	"edge":         0.7,
	"fg":           0.215,
	"fg2":          0.4,
	"fg3":          0.48,
	"field":        0.888,
	"gold":         0.78,
	"goldInk":      0.488,
	"ground":       0.93,
	"jasper":       0.486,
	"mineralField": 0.925,
	"onGold":       0.12,
	"onSel":        0.985,
	"sel":          0.48,
	"slab":         0.996,
	"stone1":       0.947,
	"stone2":       0.964,
	"stone3":       0.94,
	"stone4":       1.0,
	"vein":         0.85,
}

var ToneLightHigh = map[string]float64{
	"edge":         0.6,
	"fg":           0.15,
	"fg2":          0.34,
	"fg3":          0.42,
	"field":        0.885,
	"gold":         0.78,
	"goldInk":      0.47,
	"ground":       0.93,
	"jasper":       0.468,
	"mineralField": 0.92,
	"onGold":       0.1,
	"onSel":        0.99,
	"sel":          0.41,
	"slab":         0.996,
	"stone1":       0.948,
	"stone2":       0.964,
	"stone3":       0.938,
	"stone4":       1.0,
	"vein":         0.74,
}

var DyeBoost = map[string]float64{
	"gold":   1,
	"ground": 1,
	"vein":   1.2,
}

var DyeChroma = map[string]float64{
	"gold":   0.15,
	"ground": 0.012,
	"ink":    0.022,
	"jasper": 0.17,
	"onGold": 0.06,
	"onSel":  0.06,
	"sel":    0.15,
	"stone":  0.019,
}

var DyeFallback = map[string]float64{
	"goldChroma":   0.15,
	"goldHue":      41,
	"groundChroma": 0.01,
	"inkChroma":    0.016,
	"jasperHue":    16,
	"neutralHue":   72,
	"selChroma":    0.017,
	"stoneChroma":  0.016,
}

var DyeMineral = map[string]float64{
	"amber":  0.05,
	"jade":   0.045,
	"jasper": 0.055,
	"lapis":  0.05,
}

var DyeTint = map[string]float64{
	"low":    1.8,
	"medium": 2.6,
}

var Edition = map[string]string{
	"fedora": "#6ea5cf",
	"nixos":  "#9299d3",
	"void":   "#6daf8c",
}
