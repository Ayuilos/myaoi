package main

import "github.com/egoist/mygo/ui"

// Handcrafted multi-color editorial spot illustrations for the onboarding
// Welcome step. Rendered natively via ui.Image(*ui.SVG) with transparent
// backgrounds so they adapt cleanly to both Light and Dark themes with zero
// raster overhead.
var (
	// artFeatureTranslate depicts selection highlighting on a pale-sky note card
	// bridged by a curved terracotta arrow to a warm butter-cream translation card.
	artFeatureTranslate = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" fill="none">
  <rect x="20" y="24" width="60" height="60" rx="11" fill="#2B2623" fill-opacity="0.08"/>
  <rect x="18" y="20" width="60" height="60" rx="11" fill="#CFE6F7"/>
  <rect x="28" y="31" width="40" height="6" rx="3" fill="#9EB9CE"/>
  <rect x="28" y="45" width="40" height="6" rx="3" fill="#C76644"/>
  <line x1="27" y1="41" x2="27" y2="55" stroke="#2B2623" stroke-width="2.2" stroke-linecap="round"/>
  <circle cx="27" cy="40" r="2.2" fill="#2B2623"/>
  <circle cx="27" cy="56" r="2.2" fill="#2B2623"/>
  <line x1="69" y1="41" x2="69" y2="55" stroke="#2B2623" stroke-width="2.2" stroke-linecap="round"/>
  <circle cx="69" cy="40" r="2.2" fill="#2B2623"/>
  <circle cx="69" cy="56" r="2.2" fill="#2B2623"/>
  <rect x="28" y="59" width="40" height="6" rx="3" fill="#9EB9CE"/>
  <rect x="28" y="70" width="28" height="5" rx="2.5" fill="#9EB9CE" fill-opacity="0.75"/>
  <path d="M74 47 C87 47 92 54 92 64" stroke="#C76644" stroke-width="2.6" stroke-linecap="round"/>
  <path d="M87.5 60.5 L92 65.5 L96.5 60.5" stroke="#C76644" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/>
  <rect x="54" y="70" width="58" height="42" rx="10" fill="#2B2623" fill-opacity="0.09"/>
  <rect x="52" y="67" width="58" height="42" rx="10" fill="#F6DE9C"/>
  <rect x="61" y="77" width="38" height="5.5" rx="2.75" fill="#2B2623"/>
  <rect x="61" y="86.5" width="38" height="5.5" rx="2.75" fill="#2B2623"/>
  <rect x="61" y="96" width="26" height="5.5" rx="2.75" fill="#2B2623"/>
</svg>`))

	// artFeatureOCR depicts four terracotta viewfinder corner brackets framing a
	// tilted cream document over a pale-sky backdrop with a crisp horizontal scan
	// beam and an extracted highlight capsule.
	artFeatureOCR = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" fill="none">
  <rect x="29" y="29" width="70" height="70" rx="13" fill="#CFE6F7"/>
  <path d="M22 40 V28 C22 23.5 25.5 20 30 20 H42" stroke="#C76644" stroke-width="4.2" stroke-linecap="round" stroke-linejoin="round"/>
  <path d="M86 20 H98 C102.5 20 106 23.5 106 28 V40" stroke="#C76644" stroke-width="4.2" stroke-linecap="round" stroke-linejoin="round"/>
  <path d="M22 88 V100 C22 104.5 25.5 108 30 108 H42" stroke="#C76644" stroke-width="4.2" stroke-linecap="round" stroke-linejoin="round"/>
  <path d="M86 108 H98 C102.5 108 106 104.5 106 100 V88" stroke="#C76644" stroke-width="4.2" stroke-linecap="round" stroke-linejoin="round"/>
  <g transform="rotate(-7 64 64)">
    <rect x="40" y="35" width="48" height="60" rx="8" fill="#2B2623" fill-opacity="0.10"/>
    <rect x="38" y="33" width="48" height="60" rx="8" fill="#F6DE9C"/>
    <rect x="46" y="70" width="32" height="4.5" rx="2.25" fill="#C4B69C"/>
    <rect x="46" y="78" width="32" height="4.5" rx="2.25" fill="#2B2623"/>
    <rect x="46" y="86" width="23" height="4.5" rx="2.25" fill="#C4B69C"/>
    <rect x="59" y="51" width="36" height="14" rx="7" fill="#2B2623" fill-opacity="0.12"/>
    <rect x="57" y="49" width="36" height="14" rx="7" fill="#C76644"/>
    <rect x="64" y="54" width="22" height="4" rx="2" fill="#2B2623"/>
  </g>
  <line x1="20" y1="64" x2="108" y2="64" stroke="#C76644" stroke-width="2.6" stroke-linecap="round"/>
</svg>`))

	// artFeatureRewrite depicts wavy raw lines on a butter-cream stationery sheet
	// transformed by a diagonal terracotta fountain pen nib and sparkles into
	// perfectly aligned charcoal bars.
	artFeatureRewrite = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" fill="none">
  <rect x="36" y="29" width="60" height="78" rx="11" fill="#CFE6F7"/>
  <rect x="31" y="24" width="60" height="78" rx="11" fill="#2B2623" fill-opacity="0.08"/>
  <rect x="29" y="21" width="60" height="78" rx="11" fill="#F6DE9C"/>
  <path d="M39 36 C44 31 48 31 52 36 C56 41 61 40 66 36 C70 33 74 34 77 36" stroke="#BFA98A" stroke-width="3.2" stroke-linecap="round"/>
  <path d="M39 46 C45 43 50 43 55 46 C60 49 65 48 70 45" stroke="#BFA98A" stroke-width="3.2" stroke-linecap="round"/>
  <path d="M58 59 L59.8 63.2 L64 65 L59.8 66.8 L58 71 L56.2 66.8 L52 65 L56.2 63.2 Z" fill="#C76644"/>
  <path d="M65 53 L66.1 55.9 L69 57 L66.1 58.1 L65 61 L63.9 58.1 L61 57 L63.9 55.9 Z" fill="#C76644"/>
  <rect x="39" y="75" width="22" height="4.5" rx="2.25" fill="#2B2623"/>
  <rect x="39" y="83" width="38" height="4.5" rx="2.25" fill="#2B2623"/>
  <rect x="39" y="91" width="29" height="4.5" rx="2.25" fill="#2B2623"/>
  <path d="M74 63 L99 38 C101.2 35.8 104.8 35.8 107 38 C109.2 40.2 109.2 43.8 107 46 L82 71 Z" fill="#C76644"/>
  <path d="M74 63 L82 71 L67 77 Z" fill="#C76644"/>
  <line x1="72.5" y1="64.5" x2="80.5" y2="72.5" stroke="#FAF8F5" stroke-width="2.2" stroke-linecap="round"/>
  <line x1="67" y1="77" x2="74.5" y2="69.5" stroke="#2B2623" stroke-width="1.8" stroke-linecap="round"/>
  <circle cx="75.2" cy="68.8" r="2.1" fill="#2B2623"/>
</svg>`))

	// artFeaturePipeline depicts a left-to-right branching modular workflow of
	// rounded tiles linked by smooth charcoal curves and junction dots.
	artFeaturePipeline = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" fill="none">
  <rect x="14" y="54" width="24" height="24" rx="6" fill="#2B2623" fill-opacity="0.08"/>
  <rect x="12" y="52" width="24" height="24" rx="6" fill="#CFE6F7"/>
  <rect x="19" y="62" width="10" height="4" rx="2" fill="#2B2623"/>

  <rect x="50" y="50" width="32" height="32" rx="7" fill="#2B2623" fill-opacity="0.10"/>
  <rect x="48" y="48" width="32" height="32" rx="7" fill="#C76644"/>
  <circle cx="64" cy="64" r="5" fill="#FAF8F5"/>

  <rect x="94" y="34" width="24" height="24" rx="6" fill="#2B2623" fill-opacity="0.08"/>
  <rect x="92" y="32" width="24" height="24" rx="6" fill="#F6DE9C"/>
  <circle cx="104" cy="44" r="4.2" fill="#2B2623"/>

  <rect x="94" y="74" width="24" height="24" rx="6" fill="#2B2623" fill-opacity="0.08"/>
  <rect x="92" y="72" width="24" height="24" rx="6" fill="#CFE6F7"/>
  <rect x="99" y="82" width="10" height="4" rx="2" fill="#2B2623"/>

  <line x1="36" y1="64" x2="48" y2="64" stroke="#9B8E82" stroke-width="2.2" stroke-linecap="round"/>
  <path d="M80 64 C86 64 85 44 92 44" stroke="#9B8E82" stroke-width="2.2" stroke-linecap="round"/>
  <path d="M80 64 C86 64 85 84 92 84" stroke="#9B8E82" stroke-width="2.2" stroke-linecap="round"/>

  <circle cx="36" cy="64" r="2.7" fill="#9B8E82"/>
  <circle cx="48" cy="64" r="2.7" fill="#9B8E82"/>
  <circle cx="80" cy="64" r="2.7" fill="#9B8E82"/>
  <circle cx="92" cy="44" r="2.7" fill="#9B8E82"/>
  <circle cx="92" cy="84" r="2.7" fill="#9B8E82"/>
</svg>`))

	allOnboardingArts = map[string]*ui.SVG{
		"artFeatureTranslate": artFeatureTranslate,
		"artFeatureOCR":       artFeatureOCR,
		"artFeatureRewrite":   artFeatureRewrite,
		"artFeaturePipeline":  artFeaturePipeline,
	}
)
