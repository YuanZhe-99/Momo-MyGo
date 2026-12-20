package avidentity

import (
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	"github.com/YuanZhe-99/MyGo-MediaCore/domain"
)

// init installs the original desktop, mobile and peer conventions before any node opens.
func init() {
	domain.Install(domain.DomainSpec{
		Name: "Momo MyGo", DataName: "Momo-MyGo", AppID: "com.yuanzhe.momomygo", Version: version.Version,
		Scheme: "momo", HeaderPrefix: "X-Momo-", RegistryName: "MomoMyGo", LaunchLabel: "io.momomygo.momo", DesktopFile: "momo-mygo.desktop",
		WorkHashPrefix: "momo:work:v1:", RootHashPrefix: "momo:root:v1:", PairPrefix: "momo-pair-v1:", BundleMagic: "MOMOENC1", VariantKey: "Censor", ProfileKey: "cutProfile",
		Parse: ParseCode, ParsePath: ParseCodeFromRelPath, Profile: ExtractCutProfile, Traits: ExtractReleaseTraits,
		Kind: CutKindForProfile, Label: editionLabel, Stem: NormalizeLocalStem,
	})
}
