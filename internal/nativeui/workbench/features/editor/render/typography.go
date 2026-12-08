package render

import "github.com/wheregrassdreams/tarn/internal/typography"

// HeadingStyle is a neutral typography recipe, shared with the Markdown views.
type HeadingStyle = typography.HeadingStyle

func StyleHeading(level int, body float32) HeadingStyle {
	return typography.Style(level, body)
}

func HeadingSize(level int, body float32) float32 { return StyleHeading(level, body).Size }

func HeadingWeight(level int) int { return StyleHeading(level, 16).Weight }

func HeadingLineHeight(level int) float32 { return StyleHeading(level, 16).LineHeight }

func HeadingTopMargin(level int, body float32) float32 {
	return StyleHeading(level, body).TopMargin
}
