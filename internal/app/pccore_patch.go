package app

import "frthink/internal/core/pccore"

// Compatibility aliases keep existing app tests on the pccore patch engine.
var (
	buildVerifiedPatch      = pccore.BuildVerifiedPatch
	applyVerifiedPatch      = pccore.ApplyVerifiedPatch
	computeLocalQuoteRatio  = pccore.ComputeLocalQuoteRatio
	extractChapterEvidences = pccore.ExtractChapterEvidences
)
