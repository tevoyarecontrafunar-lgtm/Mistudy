package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// MistudyTheme implements a modern Lichess/Chess.com-inspired dark and light native theme.
type MistudyTheme struct {
	Dark bool
}

func (m MistudyTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	if m.Dark {
		switch name {
		case theme.ColorNameBackground:
			return color.NRGBA{R: 22, G: 21, B: 18, A: 255} // #161512
		case theme.ColorNameButton:
			return color.NRGBA{R: 48, G: 46, B: 43, A: 255} // #302E2B
		case theme.ColorNameDisabledButton:
			return color.NRGBA{R: 35, G: 33, B: 30, A: 255}
		case theme.ColorNameDisabled:
			return color.NRGBA{R: 110, G: 110, B: 110, A: 255}
		case theme.ColorNameError:
			return color.NRGBA{R: 204, G: 66, B: 56, A: 255}
		case theme.ColorNameFocus:
			return color.NRGBA{R: 118, G: 150, B: 86, A: 255}
		case theme.ColorNameForeground:
			return color.NRGBA{R: 230, G: 228, B: 224, A: 255}
		case theme.ColorNameHover:
			return color.NRGBA{R: 60, G: 58, B: 54, A: 255}
		case theme.ColorNameInputBackground:
			return color.NRGBA{R: 34, G: 32, B: 29, A: 255}
		case theme.ColorNameInputBorder:
			return color.NRGBA{R: 68, G: 65, B: 60, A: 255}
		case theme.ColorNameMenuBackground:
			return color.NRGBA{R: 32, G: 30, B: 27, A: 255}
		case theme.ColorNameOverlayBackground:
			return color.NRGBA{R: 28, G: 27, B: 24, A: 255}
		case theme.ColorNamePlaceHolder:
			return color.NRGBA{R: 140, G: 138, B: 132, A: 255}
		case theme.ColorNamePressed:
			return color.NRGBA{R: 75, G: 72, B: 66, A: 255}
		case theme.ColorNamePrimary:
			return color.NRGBA{R: 118, G: 150, B: 86, A: 255} // Tournament Green accent
		case theme.ColorNameScrollBar:
			return color.NRGBA{R: 85, G: 82, B: 77, A: 200}
		case theme.ColorNameSelection:
			return color.NRGBA{R: 118, G: 150, B: 86, A: 110}
		case theme.ColorNameSeparator:
			return color.NRGBA{R: 52, G: 49, B: 45, A: 255}
		case theme.ColorNameShadow:
			return color.NRGBA{R: 0, G: 0, B: 0, A: 110}
		case theme.ColorNameSuccess:
			return color.NRGBA{R: 98, G: 153, B: 36, A: 255}
		case theme.ColorNameWarning:
			return color.NRGBA{R: 229, G: 168, B: 35, A: 255}
		}
		return theme.DefaultTheme().Color(name, theme.VariantDark)
	}
	switch name {
	case theme.ColorNamePrimary:
		return color.NRGBA{R: 92, G: 128, B: 58, A: 255}
	case theme.ColorNameSuccess:
		return color.NRGBA{R: 72, G: 132, B: 36, A: 255}
	case theme.ColorNameWarning:
		return color.NRGBA{R: 204, G: 136, B: 0, A: 255}
	}
	return theme.DefaultTheme().Color(name, theme.VariantLight)
}

func (m MistudyTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

func (m MistudyTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

func (m MistudyTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 13.5
	case theme.SizeNamePadding:
		return 6
	case theme.SizeNameInnerPadding:
		return 5
	case theme.SizeNameInputRadius:
		return 5
	}
	return theme.DefaultTheme().Size(name)
}
