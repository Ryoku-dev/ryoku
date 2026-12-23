// Written by go run ./cmd/lithic-tokens from tokens.json. Do not edit by hand.
pragma Singleton

import QtQuick

QtObject {
    readonly property var alpha: ({"containerDark":0.21,"containerLight":0.16,"disabled":0.5,"focusFill":0,"hatch":0.3,"hoverFill":0.1,"hoverInk":0.1,"hoverPlane":0.06,"onSel2":0.2,"pressFill":0,"pressPlane":0.06,"pressRow":0.08,"scrimDark":0.62,"scrimLight":0.45,"workingBase":0.55})
    readonly property QtObject breakpoint: QtObject {
        readonly property int expanded: 1280
        readonly property int medium: 760
    }
    readonly property QtObject contrast: QtObject {
        readonly property real minimum: 4.5
    }
    readonly property QtObject cut: QtObject {
        readonly property int large: 8
        readonly property int menu: 8
        readonly property int mid: 8
        readonly property int notch: 12
        readonly property int overlay: 8
        readonly property int placard: 8
        readonly property int segment: 5
        readonly property int small: 8
        readonly property int toggleKnob: 2
        readonly property int toggleTrack: 4
        readonly property int token: 3
        readonly property int tooltip: 4
    }
    readonly property var dye: ({"boost":{"gold":1,"ground":1,"vein":1.2},"chroma":{"gold":0.15,"ground":0.012,"ink":0.022,"jasper":0.17,"onGold":0.06,"onSel":0.06,"sel":0.15,"stone":0.019},"fallback":{"goldChroma":0.15,"goldHue":41,"groundChroma":0.01,"inkChroma":0.016,"jasperHue":16,"neutralHue":72,"selChroma":0.017,"stoneChroma":0.016},"mineral":{"amber":0.05,"jade":0.045,"jasper":0.055,"lapis":0.05},"tint":{"low":1.8,"medium":2.6}})
    readonly property var edition: ({"fedora":"#6ea5cf","nixos":"#9299d3","void":"#6daf8c"})
    readonly property QtObject font: QtObject {
        readonly property var icons: ["Material Symbols Sharp"]
        readonly property var mono: ["Martian Mono"]
        readonly property var sans: ["Geologica"]
    }
    readonly property var minerals: ({"dark":{"amber":"#d8ad52","jade":"#7ab8a0","lapis":"#8aa2d6"},"light":{"amber":"#855d00","jade":"#25715c","lapis":"#3d5f99"}})
    readonly property QtObject motion: QtObject {
        readonly property int bladeFlex: 280
        readonly property int countUp: 640
        readonly property var curve: [0.2,0,0,1]
        readonly property var curveClose: [0.21,0.15,0.18,1.01]
        readonly property var curveMark: [0.25,0.18,0.2,1.18]
        readonly property var curveMorph: [0.21,0.15,0.18,1.01]
        readonly property var curveMove: [0.21,0.15,0.18,1.01]
        readonly property var curveOpen: [0.21,0.15,0.18,1.01]
        readonly property var curveTint: [0.2,0,0,1]
        readonly property int dialogIn: 400
        readonly property int dialogOut: 160
        readonly property int drawerIn: 480
        readonly property int drawerOut: 400
        readonly property int dropdownIn: 400
        readonly property int dropdownOut: 300
        readonly property int effects: 160
        readonly property int effectsFast: 120
        readonly property int effectsSlow: 320
        readonly property int field: 320
        readonly property int focusIn: 120
        readonly property int focusOut: 100
        readonly property int glide: 570
        readonly property int glideMax: 570
        readonly property int highlight: 1600
        readonly property int hoverIn: 130
        readonly property int hoverOut: 130
        readonly property int menuIn: 160
        readonly property int menuOut: 100
        readonly property int morph: 480
        readonly property int navigate: 200
        readonly property int notch: 200
        readonly property int pictureZoom: 500
        readonly property int placardIn: 300
        readonly property int placardLife: 5000
        readonly property int placardOut: 220
        readonly property int press: 80
        readonly property int reveal: 300
        readonly property int revealStagger: 24
        readonly property int rippleFade: 0
        readonly property int rippleGrow: 0
        readonly property int seal: 1480
        readonly property int select: 300
        readonly property int spatial: 400
        readonly property int spatialFast: 300
        readonly property int spatialSlow: 480
        readonly property int sweep: 1280
        readonly property int switchMove: 300
        readonly property int tooltipDelay: 600
        readonly property int tooltipIn: 300
        readonly property int unfold: 400
        readonly property int wakeFollow: 75
        readonly property int wakeSettle: 155
        readonly property int wheel: 140
        readonly property int working: 900
    }
    readonly property var palette: ({"accents":{"gold":"primary","jasper":"error","scrim":"scrim","sel":"primary"},"dye":{"ground":"surface","ink":"onSurface","neutral":"surfaceVariant"}})
    readonly property var signature: ({"dark":{"edge":"#6d6357","fg":"#ece2d7","fg2":"#cac1b6","fg3":"#a69d93","field":"#3d352c","gold":"#ce5e32","goldInk":"#e7774d","ground":"#0e0a07","jasper":"#f16b7d","onGold":"#000000","onSel":"#000000","onSel2":"#1a100a","scrim":"#9e000000","sel":"#ce5e32","slab":"#2e2820","stone1":"#17130e","stone2":"#211c16","stone3":"#39322a","stone4":"#352e26","vein":"#4a4138"},"darkHigh":{"edge":"#8f8478","fg":"#faf0e5","fg2":"#e3d9ce","fg3":"#c2b9ae","field":"#3c342b","gold":"#ce5e32","goldInk":"#ea784c","ground":"#060402","jasper":"#fa6777","onGold":"#000000","onSel":"#000000","onSel2":"#1a100a","scrim":"#9e000000","sel":"#ce5e32","slab":"#2a231c","stone1":"#110c08","stone2":"#1b1610","stone3":"#372f27","stone4":"#312a23","vein":"#6b6157"},"light":{"edge":"#a59d94","fg":"#1f1810","fg2":"#4e463d","fg3":"#645c53","field":"#e5e0da","gold":"#ce5e32","goldInk":"#a33e0e","ground":"#ece7e2","jasper":"#ab2944","onGold":"#000000","onSel":"#000000","onSel2":"#1a100a","scrim":"#73000000","sel":"#ce5e32","slab":"#fffdfc","stone1":"#f1ede8","stone2":"#f6f2ef","stone3":"#efeae5","stone4":"#fffffe","vein":"#d3ccc5"},"lightHigh":{"edge":"#877f76","fg":"#100a04","fg2":"#3e362e","fg3":"#544c43","field":"#e4dfd9","gold":"#ce5e32","goldInk":"#983707","ground":"#ece7e2","jasper":"#9f1c3c","onGold":"#000000","onSel":"#000000","onSel2":"#1a100a","scrim":"#73000000","sel":"#ce5e32","slab":"#fffdfc","stone1":"#f1ede8","stone2":"#f6f2ef","stone3":"#eeeae5","stone4":"#fffffe","vein":"#b0aaa2"}})
    readonly property QtObject size: QtObject {
        readonly property int badgeDot: 6
        readonly property real bladeIndeterminateFraction: 0.25
        readonly property int bladeMarker: 2
        readonly property real bladeMeterAlertAt: 0.9
        readonly property int bladeTrack: 6
        readonly property int boardColumnsAt: 860
        readonly property int boardMax: 1240
        readonly property real brandCutRatio: 0.22
        readonly property int brandMark: 40
        readonly property int brandMarkCompact: 21
        readonly property real brandOctagonApothemRatio: 0.28
        readonly property real brandOutline: 1.5
        readonly property real brandPointRatio: 0.045
        readonly property real brandPointerFarRatio: 0.31
        readonly property real brandPointerMidRatio: 0.14
        readonly property real brandPointerNearRatio: 0.06
        readonly property int cardInset: 21
        readonly property real cardPressRatio: 0.97
        readonly property int catalogueDialogWidth: 720
        readonly property int catalogueGridGap: 4
        readonly property int catalogueTileHeight: 128
        readonly property int catalogueTileWidthMax: 260
        readonly property int catalogueTileWidthMin: 200
        readonly property int chartBaseline: 1
        readonly property int chartHatchGap: 6
        readonly property int chartHatchLine: 1
        readonly property real chartLine: 1.5
        readonly property int chartTick: 4
        readonly property int controlPressCutGrow: 2
        readonly property int controlPressSink: 0
        readonly property real designPreviewRatio: 1.6
        readonly property int dialogActionGap: 8
        readonly property int dialogActionsGap: 34
        readonly property int dialogConfirmFieldGap: 21
        readonly property int dialogEnterTravel: 13
        readonly property int dialogExitTravel: 8
        readonly property int dialogMargin: 16
        readonly property int dialogPadding: 34
        readonly property int dialogScaleRatio: 1
        readonly property int dialogTitleGap: 21
        readonly property int dialogWidth: 520
        readonly property int draftAsideBelow: 600
        readonly property real draftAsideFraction: 0.36
        readonly property int draftAsideMax: 400
        readonly property int draftAsideMin: 300
        readonly property int draftFormMax: 600
        readonly property int draftWideAt: 820
        readonly property int drawerCrest: 9
        readonly property int dropdownCrest: 9
        readonly property int edgeLight: 190
        readonly property real edgeLightLine: 1.5
        readonly property int emptyBodyMax: 420
        readonly property int emptyFrame: 72
        readonly property int emptyIcon: 30
        readonly property int factsLabelWidth: 140
        readonly property int factsRowHeight: 44
        readonly property int filterCheck: 0
        readonly property int filterCountGap: 6
        readonly property int filterGap: 4
        readonly property int filterHeight: 32
        readonly property int filterInset: 13
        readonly property int filterStroke: 0
        readonly property real flakeHeightRatio: 0.7
        readonly property int flakeNominal: 9
        readonly property real flakeOutline: 1.5
        readonly property real flakeWidthRatio: 1.4
        readonly property int focusCutGrow: 2
        readonly property int focusRingGap: 2
        readonly property int focusRingWidth: 2
        readonly property int groupHeaderBottom: 6
        readonly property int groupHeaderLeft: 6
        readonly property int groupHeaderRight: 4
        readonly property int groupHeaderTop: 14
        readonly property int hairline: 1
        readonly property int headerActionsGap: 21
        readonly property int headerBottom: 26
        readonly property int headerContentGap: 21
        readonly property int headerMark: 44
        readonly property int headerMarkGap: 13
        readonly property int headerMarksGap: 4
        readonly property int headerNameCompactAt: 640
        readonly property int headerNoteGap: 4
        readonly property int headerProofGap: 8
        readonly property int headerSide: 36
        readonly property int headerTop: 30
        readonly property real iconHoverRatio: 1.1
        readonly property int iconPlaque: 40
        readonly property int iconPlaqueIcon: 20
        readonly property int iconPlaqueIconSmall: 18
        readonly property int iconPlaqueSmall: 32
        readonly property real iconPressRatio: 0.86
        readonly property int lift: 4
        readonly property int listExpanded: 384
        readonly property int listInset: 10
        readonly property int listMedium: 320
        readonly property int menuDividerInset: 8
        readonly property int menuIcon: 20
        readonly property int menuIconGap: 12
        readonly property int menuInset: 16
        readonly property int menuItem: 40
        readonly property int menuItemGap: 0
        readonly property int menuItemInset: 4
        readonly property int menuPaddingVertical: 6
        readonly property int menuShortcutGap: 13
        readonly property real menuVisibleItemsCount: 10.5
        readonly property int menuWidthMax: 360
        readonly property int menuWidthMin: 220
        readonly property int morphBow: 9
        readonly property int navBar: 0
        readonly property int navGap: 12
        readonly property int navHeight: 40
        readonly property int navHeightTop: 52
        readonly property int navIcon: 20
        readonly property int navInset: 12
        readonly property int navPlaque: 36
        readonly property int navPlaqueIcon: 20
        readonly property int newPlaqueHeight: 52
        readonly property int newPlaqueHeightCompact: 40
        readonly property int newPlaqueIcon: 21
        readonly property int newPlaqueIconCompact: 20
        readonly property int newPlaqueLabelGap: 2
        readonly property int newPlaqueWidth: 62
        readonly property int newPlaqueWidthCompact: 48
        readonly property int openScaleRatio: 1
        readonly property int paneBodyGap: 8
        readonly property int paneDecorStrip: 32
        readonly property int paneGap: 8
        readonly property int paneRightWeb: 10
        readonly property int paneTop: 10
        readonly property int pickerArrow: 20
        readonly property int pickerArrowGap: 10
        readonly property int pickerHeight: 44
        readonly property int pickerHeightRow: 44
        readonly property int pickerInset: 14
        readonly property int pickerWidthMin: 160
        readonly property real pictureZoomRatio: 1.045
        readonly property int pinnedTileMinHeight: 154
        readonly property int placardActionHeight: 32
        readonly property int placardActionInset: 13
        readonly property int placardBlade: 2
        readonly property int placardBottom: 24
        readonly property int placardHeight: 48
        readonly property int placardInset: 16
        readonly property int placardOvershoot: 2
        readonly property int placardRise: 8
        readonly property int placardStackCount: 3
        readonly property int placardStackGap: 8
        readonly property real placardSwellRatio: 0.26
        readonly property int placardTrailingInset: 8
        readonly property int placardWidthMax: 560
        readonly property int plaqueGap: 8
        readonly property int plaqueGapSmall: 6
        readonly property int plaqueHeight: 40
        readonly property int plaqueHeightSmall: 32
        readonly property int plaqueIcon: 19
        readonly property int plaqueIconSmall: 17
        readonly property int plaqueInset: 18
        readonly property int plaqueInsetSmall: 13
        readonly property int plaqueWidthMin: 0
        readonly property int popoverAnchorGap: 8
        readonly property int popoverEnterTravel: 6
        readonly property int popoverExitTravel: 4
        readonly property int progressGap: 0
        readonly property int progressStop: 0
        readonly property int railBottomColumns: 5
        readonly property int railBottomHeight: 64
        readonly property int railDestinationCompact: 48
        readonly property int railDestinationExpanded: 64
        readonly property int railDestinationIcon: 21
        readonly property int railDestinationMedium: 56
        readonly property int railExpanded: 88
        readonly property int railHomeExpanded: 56
        readonly property int railHomeMedium: 48
        readonly property int railHomeTop: 16
        readonly property int railItemBottomInset: 16
        readonly property int railItemLabelGap: 5
        readonly property int railMarkHeight: 0
        readonly property int railMarkWidth: 0
        readonly property int railMedium: 72
        readonly property int railNewYExpanded: 168
        readonly property int railNewYMedium: 152
        readonly property int railStartExpanded: 96
        readonly property int railStartMedium: 88
        readonly property int railTileGap: 8
        readonly property int rowControlGap: 21
        readonly property int rowDivider: 1
        readonly property int rowHeight: 44
        readonly property int rowHeightTall: 44
        readonly property int rowInset: 8
        readonly property int rowListGap: 4
        readonly property int rowListWheelNotch: 120
        readonly property int rowPadding: 4
        readonly property int scrollThumb: 3
        readonly property int scrollThumbInset: 0
        readonly property int scrollThumbMin: 12
        readonly property int searchClear: 32
        readonly property int searchClearInset: 6
        readonly property int searchHeight: 44
        readonly property int searchIcon: 20
        readonly property int searchIconInset: 14
        readonly property int searchLeading: 42
        readonly property int searchWidth: 280
        readonly property int sectionIndexGap: 34
        readonly property int sectionIndexInset: 13
        readonly property int sectionIndexRow: 48
        readonly property int sectionIndexRowGap: 4
        readonly property int sectionIndexWidth: 200
        readonly property int sectionInset: 0
        readonly property int segmentGap: 2
        readonly property int segmentHeight: 32
        readonly property int segmentHeightRow: 32
        readonly property int segmentInset: 0
        readonly property int segmentLabelInset: 13
        readonly property int settingsChoiceMin: 240
        readonly property int settingsControlMax: 320
        readonly property int settingsDetailGap: 2
        readonly property int settingsExpandedMax: 994
        readonly property int settingsFieldMax: 420
        readonly property int settingsInsetSide: 36
        readonly property int settingsInsetVertical: 34
        readonly property int settingsMediumMax: 760
        readonly property int settingsRowGap: 13
        readonly property int settingsTextMeasureMax: 720
        readonly property int skeletonBarGap: 8
        readonly property int skeletonBarHeight: 8
        readonly property real skeletonBarLongFraction: 0.6
        readonly property real skeletonBarShortFraction: 0.35
        readonly property int skeletonInset: 16
        readonly property int slabBelow: 21
        readonly property int slabInset: 21
        readonly property int slabTitleGap: 13
        readonly property int sliderGap: 0
        readonly property int sliderHandleHeight: 20
        readonly property int sliderHandlePress: 8
        readonly property int sliderHandleWidth: 8
        readonly property int sliderHeight: 32
        readonly property int sliderInnerCorner: 0
        readonly property real sliderKeyboardStep: 0.05
        readonly property int sliderKnobInner: 0
        readonly property int sliderStop: 0
        readonly property int sliderTrack: 6
        readonly property int sliderWidth: 160
        readonly property int splitPlaqueGap: 2
        readonly property int splitPlaqueMoreWidth: 40
        readonly property int stepperGap: 8
        readonly property int stepperUnitGap: 4
        readonly property int swatch: 44
        readonly property int tabletHeight: 56
        readonly property int tabletHeightCompact: 48
        readonly property int tabletInsetLeft: 16
        readonly property int tabletInsetRight: 12
        readonly property int tabletMark: 32
        readonly property int tabletMarkGap: 13
        readonly property int tabletProgress: 2
        readonly property int tabletTrailingMin: 72
        readonly property int tabsBaseline: 1
        readonly property int tabsBlade: 3
        readonly property int tabsHeight: 44
        readonly property int tabsLabelExtra: 24
        readonly property int tabsMaxCount: 5
        readonly property int textFieldDefaultWidth: 240
        readonly property int textFieldHeight: 44
        readonly property int textFieldHeightRow: 44
        readonly property int textFieldHelpGap: 4
        readonly property int textFieldHelpInset: 0
        readonly property int textFieldInset: 14
        readonly property int textFieldInsetRow: 14
        readonly property int textFieldLabelGap: 4
        readonly property int textFieldLine: 0
        readonly property int textFieldLineFocus: 0
        readonly property int textFieldSecretAction: 32
        readonly property int textFieldSecretInset: 6
        readonly property int textFieldStroke: 1
        readonly property int textFieldStrokeFocus: 1
        readonly property int toggleCheck: 0
        readonly property int toggleHalo: 0
        readonly property int toggleHeight: 22
        readonly property int toggleInset: 4
        readonly property int toggleKnob: 14
        readonly property int toggleKnobOn: 14
        readonly property int toggleKnobPress: 14
        readonly property int toggleLabelGap: 8
        readonly property int toggleStroke: 1
        readonly property int toggleWidth: 40
        readonly property int tooltipAnchorGap: 8
        readonly property int tooltipPaddingHorizontal: 8
        readonly property int tooltipPaddingVertical: 6
        readonly property int tooltipTravel: 8
        readonly property int tooltipWidthMax: 320
        readonly property int wakeReach: 120
        readonly property int wakeSwell: 7
        readonly property int windowDefaultHeight: 800
        readonly property int windowDefaultWidth: 1280
        readonly property int windowMinHeight: 520
        readonly property int windowMinWidth: 640
        readonly property int workContentInset: 34
        readonly property int workPaneRise: 13
        readonly property int workingFlakeCount: 3
        readonly property real workingFlakeGapRatio: 0.1
        readonly property real workingFlakeHeightRatio: 0.5
        readonly property real workingFlakeWidthRatio: 0.2
        readonly property int workingStroke: 0
    }
    readonly property QtObject space: QtObject {
        readonly property int s1: 4
        readonly property int s2: 8
        readonly property int s3: 13
        readonly property int s4: 21
        readonly property int s5: 34
        readonly property int s6: 55
    }
    readonly property var tone: ({"dark":{"edge":0.505,"fg":0.918,"fg2":0.815,"fg3":0.7,"field":0.335,"gold":0.82,"goldInk":0.82,"ground":0.15,"jasper":0.74,"mineralField":0.305,"onGold":0.28,"onSel":0.28,"sel":0.82,"slab":0.28,"stone1":0.189,"stone2":0.23,"stone3":0.322,"stone4":0.306,"vein":0.383},"darkHigh":{"edge":0.62,"fg":0.96,"fg2":0.89,"fg3":0.79,"field":0.33,"gold":0.88,"goldInk":0.88,"ground":0.11,"jasper":0.78,"mineralField":0.345,"onGold":0.16,"onSel":0.16,"sel":0.88,"slab":0.262,"stone1":0.16,"stone2":0.205,"stone3":0.312,"stone4":0.292,"vein":0.5},"light":{"edge":0.7,"fg":0.215,"fg2":0.4,"fg3":0.48,"field":0.908,"gold":0.78,"goldInk":0.488,"ground":0.93,"jasper":0.486,"mineralField":0.925,"onGold":0.12,"onSel":0.985,"sel":0.48,"slab":0.996,"stone1":0.947,"stone2":0.964,"stone3":0.94,"stone4":1.0,"vein":0.85},"lightHigh":{"edge":0.6,"fg":0.15,"fg2":0.34,"fg3":0.42,"field":0.905,"gold":0.78,"goldInk":0.47,"ground":0.93,"jasper":0.468,"mineralField":0.92,"onGold":0.1,"onSel":0.99,"sel":0.41,"slab":0.996,"stone1":0.948,"stone2":0.964,"stone3":0.938,"stone4":1.0,"vein":0.74}})
    readonly property QtObject type: QtObject {
        readonly property QtObject body: QtObject {
            readonly property string family: "sans"
            readonly property int line: 20
            readonly property int size: 14
            readonly property int weight: 400
        }
        readonly property QtObject caption: QtObject {
            readonly property string family: "sans"
            readonly property int line: 16
            readonly property int size: 12
            readonly property int weight: 400
        }
        readonly property QtObject detail: QtObject {
            readonly property string family: "sans"
            readonly property int line: 18
            readonly property int size: 13
            readonly property int weight: 400
        }
        readonly property QtObject group: QtObject {
            readonly property string family: "sans"
            readonly property int line: 16
            readonly property int size: 12
            readonly property int weight: 500
        }
        readonly property QtObject label: QtObject {
            readonly property string family: "sans"
            readonly property int line: 16
            readonly property int size: 13
            readonly property int weight: 500
        }
        readonly property QtObject mono: QtObject {
            readonly property string family: "mono"
            readonly property int line: 16
            readonly property int size: 10
            readonly property int weight: 400
        }
        readonly property QtObject monoSm: QtObject {
            readonly property string family: "mono"
            readonly property int line: 15
            readonly property int size: 9
            readonly property int weight: 400
        }
        readonly property QtObject name: QtObject {
            readonly property string family: "sans"
            readonly property int line: 56
            readonly property int size: 52
            readonly property int weight: 700
        }
        readonly property QtObject proof: QtObject {
            readonly property string family: "sans"
            readonly property int line: 21
            readonly property int size: 15
            readonly property int weight: 400
        }
        readonly property QtObject row: QtObject {
            readonly property string family: "sans"
            readonly property int line: 20
            readonly property int size: 15
            readonly property int weight: 500
        }
        readonly property QtObject section: QtObject {
            readonly property string family: "sans"
            readonly property int line: 28
            readonly property int size: 21
            readonly property int weight: 700
        }
        readonly property QtObject sentence: QtObject {
            readonly property string family: "sans"
            readonly property int line: 40
            readonly property int size: 34
            readonly property int weight: 700
        }
        readonly property QtObject title: QtObject {
            readonly property string family: "sans"
            readonly property int line: 20
            readonly property int size: 15
            readonly property int weight: 500
        }
    }
}
