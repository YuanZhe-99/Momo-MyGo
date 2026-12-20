package avidentity

import "github.com/YuanZhe-99/MyGo-MediaCore/identity"

import "testing"

func TestValidID(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"valid hex", "0123456789abcdef0123456789abcdef", true},
		{"uppercase rejected", "0123456789ABCDEF0123456789abcdef", false},
		{"too short", "0123456789abcdef", false},
		{"path traversal", "../../etc/passwd0000000000000000", false},
		{"non hex", "0123456789abcdef0123456789abcdeg", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := identity.ValidID(tc.in); got != tc.want {
				t.Fatalf("identity.ValidID(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestParseCode(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantNS   string
		wantCode string
		wantPart int
		wantOK   bool
	}{
		{"standard dash", "MOMO-104.mp4", NamespaceStandard, "MOMO-104", 0, true},
		{"standard underscore lowercase", "kaze_00218.mkv", NamespaceStandard, "KAZE-218", 0, true},
		{"fullwidth unicode", "ＳＯＲＡ－０４２ [4K].mp4", NamespaceStandard, "SORA-042", 0, true},
		{"multipart cd suffix", "HARU-309-CD2.mp4", NamespaceStandard, "HARU-309", 2, true},
		{"multipart pt suffix", "MOMO-104_pt1.mkv", NamespaceStandard, "MOMO-104", 1, true},
		{"numeric prefix studio", "300MIUM-1000.mp4", NamespaceStandard, "300MIUM-1000", 0, true},
		{"fc2 ppv", "FC2-PPV-1234567.mp4", NamespaceFC2, "FC2-PPV-1234567", 0, true},
		{"fc2 spaces", "fc2 ppv 001234567.mkv", NamespaceFC2, "FC2-PPV-1234567", 0, true},
		{"uncensored date underscore", "010126_001.mp4", NamespaceUncensored, "010126-001", 0, true},
		{"heyzo", "heyzo 1234.mp4", NamespaceUncensored, "HEYZO-1234", 0, true},
		{"tokyo hot", "Tokyo-Hot n1234.mp4", NamespaceUncensored, "TOKYOHOT-N1234", 0, true},
		{"unmatched home clip", "Summer Harbor Walk.mp4", NamespaceLocal, "", 0, false},
		{"empty", "   ", NamespaceLocal, "", 0, false},
		// Bug 1: underscore boundaries (must not behave like \b).
		{"underscore suffix C", "ABC-123_C.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"underscore suffix UC", "ABC-123_UC.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"underscore suffix CH", "ABC-123_CH.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"underscore suffix 4K", "ABC-123_4K.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"underscore suffix FHD", "ABC-123_FHD.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"underscore suffix 1080p", "ABC-123_1080p.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"underscore site prefix", "site_ABC-123.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"date code underscore fhd", "010123_001_fhd.mp4", NamespaceUncensored, "010123-001", 0, true},
		{"multipart underscore middle", "MOMO-104_CD2_FHD.mkv", NamespaceStandard, "MOMO-104", 2, true},
		// Bug 2: attached single-letter suffixes.
		{"attached C", "ABC-123C.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"attached U", "ABC-123U.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"attached z", "IBW-123z.mp4", NamespaceStandard, "IBW-123", 0, true},
		// Bug 3: compact and dot codes.
		{"compact std", "ABC123.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"compact padded std", "ssis00001.mp4", NamespaceStandard, "SSIS-001", 0, true},
		{"compact fc2ppv", "FC2PPV1234567.mp4", NamespaceFC2, "FC2-PPV-1234567", 0, true},
		{"compact fc2", "FC21234567.mp4", NamespaceFC2, "FC2-PPV-1234567", 0, true},
		{"compact heyzo", "HEYZO1234.mp4", NamespaceUncensored, "HEYZO-1234", 0, true},
		{"dot std", "ABC.123.mp4", NamespaceStandard, "ABC-123", 0, true},
		// Bug 4: retry folded when bracket-stripped text has no match.
		{"bracketed code with title", "[ABC-123] Sample Title.mp4", NamespaceStandard, "ABC-123", 0, true},
		{"cjk bracketed code with title", "【MOMO-104】Sample.mkv", NamespaceStandard, "MOMO-104", 0, true},
		{"parens code with title", "(T28-123) Sample.mp4", NamespaceStandard, "T28-123", 0, true},
		{"outside code beats bracketed tag", "[HD-01] [ABC-123] MOMO-104.mp4", NamespaceStandard, "MOMO-104", 0, true},
		// Bug 5: interleaved digits, 1-letter, 4-digit prefix, standalone TokyoHot, DMM, 6-digit std, 4-digit FC2.
		{"interleaved T28", "T28-123.mp4", NamespaceStandard, "T28-123", 0, true},
		{"interleaved S2MBD", "S2MBD-001.mp4", NamespaceStandard, "S2MBD-001", 0, true},
		{"interleaved M2G", "M2G-001.mp4", NamespaceStandard, "M2G-001", 0, true},
		{"interleaved K9", "K9-123.mp4", NamespaceStandard, "K9-123", 0, true},
		{"one letter prefix", "C-1234.mp4", NamespaceStandard, "C-1234", 0, true},
		{"four digit prefix", "1000GIRI-001.mp4", NamespaceStandard, "1000GIRI-001", 0, true},
		{"standalone tokyohot n", "n1234.mp4", NamespaceUncensored, "TOKYOHOT-N1234", 0, true},
		{"standalone tokyohot k", "k1234_fhd.mp4", NamespaceUncensored, "TOKYOHOT-K1234", 0, true},
		{"dmm cid h_ prefix", "h_086abp00123.mp4", NamespaceStandard, "ABP-123", 0, true},
		{"dmm cid h_ suffix", "site_h_086abp00123_C.mkv", NamespaceStandard, "ABP-123", 0, true},
		{"six digit std", "ABC-123456.mp4", NamespaceStandard, "ABC-123456", 0, true},
		{"four digit fc2", "FC2-PPV-1234.mp4", NamespaceFC2, "FC2-PPV-1234", 0, true},
		{"four digit fc2 short", "FC2-1234.mp4", NamespaceFC2, "FC2-PPV-1234", 0, true},
		{"separated beats compact prefix", "site123_ABC-456.mp4", NamespaceStandard, "ABC-456", 0, true},
		{"skip denied tag before valid code", "HD-01_ABC-123.mp4", NamespaceStandard, "ABC-123", 0, true},
		// Bug 6: false positives strictly rejected.
		{"fp ep 01", "ep 01.mp4", NamespaceLocal, "", 0, false},
		{"fp vol 02", "vol 02.mp4", NamespaceLocal, "", 0, false},
		{"fp HD-01", "HD-01.mp4", NamespaceLocal, "", 0, false},
		{"fp 4K-02", "4K-02.mp4", NamespaceLocal, "", 0, false},
		{"fp 1080p", "1080p.mp4", NamespaceLocal, "", 0, false},
		{"fp 2024", "2024.mp4", NamespaceLocal, "", 0, false},
		{"fp 2024-01", "2024-01.mp4", NamespaceLocal, "", 0, false},
		{"fp x264", "x264.mp4", NamespaceLocal, "", 0, false},
		{"fp x265", "x265.mp4", NamespaceLocal, "", 0, false},
		{"fp h-264", "H-264.mp4", NamespaceLocal, "", 0, false},
		{"fp av1", "av1.mp4", NamespaceLocal, "", 0, false},
		{"fp cd1", "cd1.mp4", NamespaceLocal, "", 1, false},
		{"fp part1", "part1.mp4", NamespaceLocal, "", 1, false},
		{"fp disc1", "disc1.mp4", NamespaceLocal, "", 1, false},
		{"fp mp4", "mp4", NamespaceLocal, "", 0, false},
		{"fp mkv", "mkv", NamespaceLocal, "", 0, false},
		{"fp season episode", "S01E02.mp4", NamespaceLocal, "", 0, false},
		{"fp resolution suffix", "ABC-1080p.mp4", NamespaceLocal, "", 0, false},
		{"fp one letter two digits", "A-01.mp4", NamespaceLocal, "", 0, false},
		{"fp eight digit date", "20240101_001.mp4", NamespaceLocal, "", 0, false},
		// Multi-part / multi-video & 7-8 digit standard codes (#26).
		{"7-digit std", "XX-1234565.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"8-digit std", "ABC-12345678.mp4", NamespaceStandard, "ABC-12345678", 0, true},
		{"bare part dash 1", "XX-1234565-1.mp4", NamespaceStandard, "XX-1234565", 1, true},
		{"bare part dash 2", "XX-1234565-2.mp4", NamespaceStandard, "XX-1234565", 2, true},
		{"bare part underscore 1", "XX-1234565_1.mp4", NamespaceStandard, "XX-1234565", 1, true},
		{"bare part double underscore", "XX-1234565__2.mp4", NamespaceStandard, "XX-1234565", 2, true},
		{"bare part double dash", "XX-1234565--2.mp4", NamespaceStandard, "XX-1234565", 2, true},
		{"bare part mixed sep", "XX-1234565-_3.mp4", NamespaceStandard, "XX-1234565", 3, true},
		{"bare part zero padded", "XX-1234565-01.mp4", NamespaceStandard, "XX-1234565", 1, true},
		{"bare part before C tag", "XX-1234565-1_C.mp4", NamespaceStandard, "XX-1234565", 1, true},
		{"bare part after C tag", "XX-1234565_C_1.mp4", NamespaceStandard, "XX-1234565", 1, true},
		{"bare part after 1080p tag", "XX-1234565_1080p_av1_2.mkv", NamespaceStandard, "XX-1234565", 2, true},
		{"explicit part hyphen", "XX-1234565-part-2.mp4", NamespaceStandard, "XX-1234565", 2, true},
		{"explicit cd underscore", "XX-1234565_CD_01.mp4", NamespaceStandard, "XX-1234565", 1, true},
		{"fc2 part dash", "FC2-PPV-1234565-1.mp4", NamespaceFC2, "FC2-PPV-1234565", 1, true},
		{"fc2 part double underscore", "FC2-PPV-1234565__2.mp4", NamespaceFC2, "FC2-PPV-1234565", 2, true},
		{"date code part", "010123-001_1.mp4", NamespaceUncensored, "010123-001", 1, true},
		{"paren part", "XX-1234565 (2).mp4", NamespaceStandard, "XX-1234565", 2, true},
		{"bracketed code paren part", "[XX-1234565] (3).mp4", NamespaceStandard, "XX-1234565", 3, true},
		// Trailing tokens that must NOT be misread as part numbers.
		{"not part date second seg", "010123-001.mp4", NamespaceUncensored, "010123-001", 0, true},
		{"not part year", "XX-1234565-2024.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part year then month", "XX-1234565-2024-01.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part 4K", "XX-1234565-4K.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part 1080p", "XX-1234565-1080p.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part 60fps", "XX-1234565-60fps.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part 10bit", "XX-1234565-10bit.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part 500mb", "XX-1234565-500mb.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part x264", "XX-1234565-x264.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part h265", "XX-1234565-h265.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part av1", "XX-1234565-av1.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part C tag", "XX-1234565-C.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part UC tag", "XX-1234565-UC.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part U tag", "XX-1234565-U.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part zero", "XX-1234565-00.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part over 99", "XX-1234565-100.mp4", NamespaceStandard, "XX-1234565", 0, true},
		{"not part paren year", "XX-1234565 (2024).mp4", NamespaceStandard, "XX-1234565", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseCode(tc.raw)
			if got.Matched != tc.wantOK || got.Namespace != tc.wantNS || got.Code != tc.wantCode || got.Part != tc.wantPart {
				t.Fatalf("ParseCode(%q) = %+v, want ns=%q code=%q part=%d matched=%v",
					tc.raw, got, tc.wantNS, tc.wantCode, tc.wantPart, tc.wantOK)
			}
		})
	}
}

func TestMediaIDDeterminismAndLocalUniqueness(t *testing.T) {
	a, err := identity.MediaIDForCode(NamespaceStandard, "MOMO-104")
	if err != nil {
		t.Fatal(err)
	}
	b, err := identity.MediaIDForCode("STD", "momo-104")
	if err != nil {
		t.Fatal(err)
	}
	if a != b || !identity.ValidID(string(a)) {
		t.Fatalf("expected identical valid deterministic MediaIDs, got %q and %q", a, b)
	}
	if _, err := identity.MediaIDForCode(NamespaceLocal, "MOMO-104"); err == nil {
		t.Fatal("expected error for local namespace deterministic identity.MediaID")
	}
	l1, l2 := identity.NewLocalMediaID(), identity.NewLocalMediaID()
	if l1 == l2 || !identity.ValidID(string(l1)) || !identity.ValidID(string(l2)) {
		t.Fatalf("expected distinct valid local MediaIDs, got %q and %q", l1, l2)
	}
}

func TestSameTimelineRequiresCompatibleEdition(t *testing.T) {
	mid, _ := identity.MediaIDForCode(NamespaceStandard, "SORA-042")
	std := identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Original", CutKind: CutStandard, DurationMs: 7200_000, PartCount: 1}
	dir := identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Director's Cut", CutKind: CutDirectorsCut, DurationMs: 8040_000, PartCount: 1}
	sameCutCopy := identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Original AV1", CutKind: CutStandard, DurationMs: 7201_000, PartCount: 1}

	if !identity.SameTimeline(std, std) {
		t.Fatal("edition must match itself")
	}
	if identity.SameTimeline(std, dir) {
		t.Fatal("different cuts of same identity.MediaID must not share timeline")
	}
	if !identity.SameTimeline(std, sameCutCopy) {
		t.Fatal("same cut within tolerance should be timeline-compatible")
	}
	jitter8s := identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Original", CutKind: CutStandard, DurationMs: 7208_000, PartCount: 1}
	if !identity.SameTimeline(std, jitter8s) {
		t.Fatal("8s jitter on 7200s video should be timeline-compatible")
	}
	trimmed60s := identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Original", CutKind: CutStandard, DurationMs: 7260_000, PartCount: 1}
	if identity.SameTimeline(std, trimmed60s) {
		t.Fatal("60s difference on 7200s video must exceed 30s tolerance")
	}
	labeledVR := identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "VR180", CutKind: CutStandard, DurationMs: 7200_000, PartCount: 1}
	if identity.SameTimeline(std, labeledVR) {
		t.Fatal("conflicting cut profiles in non-empty Labels must not match identity.SameTimeline")
	}
	// Callers comparing a synthetic probe edition with empty Label rely on CutKind + duration.
	unlabeledProbe := identity.Edition{MediaID: mid, CutKind: CutStandard, DurationMs: 7200_000, PartCount: 1}
	if !identity.SameTimeline(labeledVR, unlabeledProbe) {
		t.Fatal("empty Label on synthetic probe edition must remain compatible when CutKind and duration match")
	}
}

func TestTimelineToleranceMs(t *testing.T) {
	cases := []struct {
		a, b, want int64
	}{
		{0, 0, 5000},
		{600_000, 120_000, 5000},
		{1000_000, 1200_000, 5000},
		{3600_000, 4200_000, 18000},
		{7200_000, 7208_000, 30000},
	}
	for _, tc := range cases {
		if got := identity.TimelineToleranceMs(tc.a, tc.b); got != tc.want {
			t.Errorf("identity.TimelineToleranceMs(%d, %d) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestExtractCutProfileAndCutKind(t *testing.T) {
	cases := []struct {
		in       string
		want     CutProfile
		wantKind string
	}{
		{"SORA-042.mp4", CutProfile{}, CutStandard},
		{"SORA-042-C.mp4", CutProfile{}, CutStandard},
		{"SORA-042_C_CHS_中文字幕.mp4", CutProfile{}, CutStandard},
		{"SORA-042C.mp4", CutProfile{}, CutStandard},
		{"VR-001.mp4", CutProfile{}, CutStandard},
		{"DC-001.mp4", CutProfile{}, CutStandard},
		{"SP-042.mp4", CutProfile{}, CutStandard},
		{"ABC-360.mp4", CutProfile{}, CutStandard},
		{"ABC-123-U.mp4", CutProfile{Variant: "uncensored"}, CutUncut},
		{"ABC-123U.mp4", CutProfile{Variant: "uncensored"}, CutUncut},
		{"ABC-123_UC.mp4", CutProfile{Variant: "uncensored"}, CutUncut},
		{"ABC-123 [無修正].mp4", CutProfile{Variant: "uncensored"}, CutUncut},
		{"ABC-123_decen.mp4", CutProfile{Variant: "decensored"}, CutUncut},
		{"ABC-123 [Reduced Mosaic].mp4", CutProfile{Variant: "reduced_mosaic"}, CutStandard},
		{"ABC-123_mosaic.mp4", CutProfile{Variant: "censored"}, CutStandard},
		{"ABC-123-DC.mp4", CutProfile{Cut: "directors_cut"}, CutDirectorsCut},
		{"Director's Cut", CutProfile{Cut: "directors_cut"}, CutDirectorsCut},
		{"ABC-123 [Extended].mp4", CutProfile{Cut: "extended"}, CutUncut},
		{"ABC-123_theatrical.mp4", CutProfile{Cut: "theatrical"}, CutStandard},
		{"ABC-123 (Unrated).mp4", CutProfile{Cut: "uncut"}, CutUncut},
		{"ABC-123_Bonus.mp4", CutProfile{Cut: "special"}, CutStandard},
		{"ABC-123-trailer.mp4", CutProfile{Cut: "sample"}, CutOther},
		{"VR-001 [VR180].mp4", CutProfile{Projection: "vr"}, CutOther},
		{"VR180", CutProfile{Projection: "vr"}, CutOther},
		{"MKX200", CutProfile{Projection: "vr"}, CutOther},
		{"ABC-123_leaked.mp4", CutProfile{Variant: "uncensored"}, CutUncut},
		{"ABC-123_HSBS.mp4", CutProfile{Projection: "3d"}, CutOther},
		{"ABC-123_360.mp4", CutProfile{}, CutStandard},
	}
	for _, tc := range cases {
		got := ExtractCutProfile(tc.in)
		if got != tc.want {
			t.Errorf("ExtractCutProfile(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
		if kind := CutKindForProfile(got); kind != tc.wantKind {
			t.Errorf("CutKindForProfile(%+v) = %q, want %q", got, kind, tc.wantKind)
		}
	}
}

func TestNormalizeLocalStem(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Summer Harbor Walk 1080p x264.mp4", "summer harbor walk"},
		{"Summer.Harbor.Walk.2160p.AV1.10bit-SVTAV1.mkv", "summer harbor walk"},
		{"dir/Summer Harbor Walk [h.264] (WEB-DL) crf23 60fps 5000kbps.mkv", "summer harbor walk"},
		{"Summer Harbor Walk - C.mp4", "summer harbor walk"},
		{"夏の港散歩_1080p_AV1.mkv", "夏の港散歩"},
		{"video.mp4", ""},
		{"sample_1080p.mkv", ""},
		{"ab.mp4", ""},
		{"IMG.mp4", ""},
	}
	for _, tc := range cases {
		if got := NormalizeLocalStem(tc.in); got != tc.want {
			t.Errorf("NormalizeLocalStem(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSameReencode(t *testing.T) {
	mid, _ := identity.MediaIDForCode(NamespaceStandard, "XX-1234565")
	a := identity.FileIdentity{MediaID: mid, Namespace: NamespaceStandard, Code: "XX-1234565", FileName: "XX-1234565_1080p_h264.mp4", DurationMs: 7200_000}
	b := identity.FileIdentity{MediaID: mid, Namespace: NamespaceStandard, Code: "XX-1234565", FileName: "XX-1234565-C_av1.mkv", DurationMs: 7208_000}
	if !identity.SameReencode(a, b) {
		t.Fatal("same code with -C sub tag and 8s jitter should match identity.SameReencode")
	}

	// Distinct multi-part files must NOT match identity.SameReencode.
	p1 := identity.FileIdentity{MediaID: mid, Namespace: NamespaceStandard, Code: "XX-1234565", FileName: "XX-1234565-1.mp4", PartNumber: 1, PartCount: 2, DurationMs: 3600_000}
	p2 := identity.FileIdentity{MediaID: mid, Namespace: NamespaceStandard, Code: "XX-1234565", FileName: "XX-1234565-2.mp4", PartNumber: 2, PartCount: 2, DurationMs: 3600_000}
	if identity.SameReencode(p1, p2) {
		t.Fatal("distinct parts XX-1234565-1 and XX-1234565-2 must not match identity.SameReencode")
	}

	// Uncensored / DC / VR strictly split from untagged.
	for _, fn := range []string{"XX-1234565-UC.mp4", "XX-1234565-DC.mp4", "XX-1234565-VR.mp4"} {
		other := a
		other.FileName = fn
		if identity.SameReencode(a, other) {
			t.Fatalf("untagged must not match %q", fn)
		}
	}

	// Unknown duration never matches.
	noDur := a
	noDur.DurationMs = 0
	if identity.SameReencode(a, noDur) {
		t.Fatal("unknown duration must not match")
	}

	// Codeless local files match only on non-empty normalized stem + duration.
	l1 := identity.FileIdentity{Namespace: NamespaceLocal, FileName: "Summer Harbor Walk 1080p x264.mp4", DurationMs: 1800_000}
	l2 := identity.FileIdentity{Namespace: NamespaceLocal, FileName: "Summer.Harbor.Walk.AV1.mkv", DurationMs: 1804_000}
	if !identity.SameReencode(l1, l2) {
		t.Fatal("matching normalized local stem should match identity.SameReencode")
	}
	g1 := identity.FileIdentity{Namespace: NamespaceLocal, FileName: "video.mp4", DurationMs: 1800_000}
	g2 := identity.FileIdentity{Namespace: NamespaceLocal, FileName: "video.mkv", DurationMs: 1800_000}
	if identity.SameReencode(g1, g2) {
		t.Fatal("generic local stems must not match identity.SameReencode")
	}
	if identity.SameReencode(a, l1) {
		t.Fatal("coded and local files must not match identity.SameReencode")
	}

	if identity.FormatPartTag(0) != "" || identity.FormatPartTag(-1) != "" || identity.FormatPartTag(1) != "cd1" || identity.FormatPartTag(2) != "cd2" {
		t.Fatalf("unexpected identity.FormatPartTag outputs: %q %q %q", identity.FormatPartTag(0), identity.FormatPartTag(1), identity.FormatPartTag(2))
	}
}

func TestParseCodeUncensoredLeakAndAttachedSuffixes(t *testing.T) {
	cases := []struct {
		raw        string
		wantNS     string
		wantCode   string
		wantPart   int
		wantOK     bool
		wantCensor string
		wantLeak   bool
		wantZHSub  bool
	}{
		{"XXX-123-Uncensored Leak.mp4", NamespaceStandard, "XXX-123", 0, true, "uncensored", true, false},
		{"ABC-123-Uncensored Leak-C.mkv", NamespaceStandard, "ABC-123", 0, true, "uncensored", true, true},
		{"ABC-123-UncensoredLeak.mp4", NamespaceStandard, "ABC-123", 0, true, "uncensored", true, false},
		{"ABC-123UncensoredLeak.mp4", NamespaceStandard, "ABC-123", 0, true, "uncensored", true, false},
		{"ABC-123UC.mp4", NamespaceStandard, "ABC-123", 0, true, "uncensored", false, true},
		{"ABC-123CU.mp4", NamespaceStandard, "ABC-123", 0, true, "uncensored", false, true},
		{"ABC-123CH.mp4", NamespaceStandard, "ABC-123", 0, true, "", false, true},
		{"ABC-123RM.mp4", NamespaceStandard, "ABC-123", 0, true, "reduced_mosaic", false, false},
		{"ABC-123VR.mp4", NamespaceStandard, "ABC-123", 0, true, "", false, false},
		{"ABC123UC.mp4", NamespaceStandard, "ABC-123", 0, true, "uncensored", false, true},
		{"FC2-PPV-1234567UC.mp4", NamespaceFC2, "FC2-PPV-1234567", 0, true, "uncensored", false, true},
		{"010123-001UC.mp4", NamespaceUncensored, "010123-001", 0, true, "uncensored", false, true},
		{"XXX-AV-12345.mp4", NamespaceUncensored, "XXX-AV-12345", 0, true, "", false, false},
		{"XXX-AV-12345-Uncensored Leak.mp4", NamespaceUncensored, "XXX-AV-12345", 0, true, "uncensored", true, false},
		{"MKBD-S123.mp4", NamespaceUncensored, "MKBD-S123", 0, true, "", false, false},
		{"H4610-KI1234.mp4", NamespaceUncensored, "H4610-KI1234", 0, true, "", false, false},
		{"S-CUTE-123.mp4", NamespaceStandard, "S-CUTE-123", 0, true, "", false, false},
		{"KIN8TENGOKU-1234.mp4", NamespaceUncensored, "KIN8TENGOKU-1234", 0, true, "", false, false},
		{"site.com-01-ABC-123.mp4", NamespaceStandard, "ABC-123", 0, true, "", false, false},
		{"site.org-01-ABC-123.mp4", NamespaceStandard, "ABC-123", 0, true, "", false, false},
		{"site.com123-ABC-123.mp4", NamespaceStandard, "ABC-123", 0, true, "", false, false},
		{"ORG-101.mp4", NamespaceStandard, "ORG-101", 0, true, "", false, false},
		{"SKY-HD-123.mp4", NamespaceUncensored, "SKYHD-123", 0, true, "", false, false},
		{"HEYZO_HD_1234_full.mp4", NamespaceUncensored, "HEYZO-1234", 0, true, "", false, false},
		{"C0930-HITOZUMA1234.mp4", NamespaceUncensored, "C0930-HITOZUMA1234", 0, true, "", false, false},
		{"ABC-123SUB.mp4", NamespaceStandard, "ABC-123", 0, true, "", false, false},
		{"ABC-123CD1.mp4", NamespaceStandard, "ABC-123", 1, true, "", false, false},
		{"ABC\u2212123.mp4", NamespaceStandard, "ABC-123", 0, true, "", false, false},
		{"ABC-123-UncensoredLeak-2.mp4", NamespaceStandard, "ABC-123", 2, true, "uncensored", true, false},
		{"ABC-123-無碼流出.mp4", NamespaceStandard, "ABC-123", 0, true, "uncensored", true, false},
		{"ABC-123-无码流出.mp4", NamespaceStandard, "ABC-123", 0, true, "uncensored", true, false},
		{"ABC-123-破壊版.mp4", NamespaceStandard, "ABC-123", 0, true, "uncensored", false, false},
		{"ABC-123.flv", NamespaceStandard, "ABC-123", 0, true, "", false, false},
		{"C-1234.mp4", NamespaceStandard, "C-1234", 0, true, "", false, false},
		{"DC-001.mp4", NamespaceStandard, "DC-001", 0, true, "", false, false},
		{"ABC-1080p.mp4", NamespaceLocal, "", 0, false, "", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			got := ParseCode(tc.raw)
			if got.Matched != tc.wantOK || got.Namespace != tc.wantNS || got.Code != tc.wantCode || got.Part != tc.wantPart {
				t.Fatalf("ParseCode(%q) = %+v, want ns=%q code=%q part=%d ok=%v", tc.raw, got, tc.wantNS, tc.wantCode, tc.wantPart, tc.wantOK)
			}
			prof := ExtractCutProfile(tc.raw)
			if prof.Variant != tc.wantCensor {
				t.Fatalf("ExtractCutProfile(%q).Variant = %q, want %q", tc.raw, prof.Variant, tc.wantCensor)
			}
			tr := ExtractReleaseTraits(tc.raw)
			if tr.Special != tc.wantLeak || tr.ChineseSub != tc.wantZHSub {
				t.Fatalf("ExtractReleaseTraits(%q) = %+v, want leak=%v zh=%v", tc.raw, tr, tc.wantLeak, tc.wantZHSub)
			}
		})
	}
	if prof := ExtractCutProfile("ABC-123VR.mp4"); prof.Projection != "vr" {
		t.Fatalf("expected vr projection for ABC-123VR.mp4, got %+v", prof)
	}
	if p, ok := ParseCodeFromRelPath("Studio/ABC-456/HD/video.mp4"); !ok || p.Code != "ABC-456" {
		t.Fatalf("ParseCodeFromRelPath nested = (%+v, %v), want ABC-456", p, ok)
	}
	if p, ok := ParseCodeFromRelPath("Studio/ABC-456/cd2.mp4"); !ok || p.Code != "ABC-456" || p.Part != 2 {
		t.Fatalf("ParseCodeFromRelPath part = (%+v, %v), want ABC-456 part 2", p, ok)
	}
	partCases := []struct {
		raw      string
		wantCode string
		wantPart int
	}{
		{"ABC-123CD1.mp4", "ABC-123", 1},
		{"ABC-123CD02.mp4", "ABC-123", 2},
		{"ABC-123PART1.mkv", "ABC-123", 1},
		{"ABC-123PT2.mp4", "ABC-123", 2},
		{"ABC-123-disk2.mp4", "ABC-123", 2},
		{"ABC-123-ep1.mp4", "ABC-123", 1},
		{"ABC-123_EP02.mp4", "ABC-123", 2},
		{"ABC-123(1).mp4", "ABC-123", 1},
		{"ABC-123(02).mp4", "ABC-123", 2},
	}
	for _, tc := range partCases {
		got := ParseCode(tc.raw)
		if !got.Matched || got.Code != tc.wantCode || got.Part != tc.wantPart {
			t.Fatalf("ParseCode(%q) = %+v, want code=%q part=%d", tc.raw, got, tc.wantCode, tc.wantPart)
		}
	}
	if p, ok := ParseCodeFromRelPath("ABC-456/1.mp4"); !ok || p.Code != "ABC-456" || p.Part != 1 {
		t.Fatalf("ParseCodeFromRelPath bare numeric = (%+v, %v), want ABC-456 part 1", p, ok)
	}
	if p, ok := ParseCodeFromRelPath("ABC-456/02.mp4"); !ok || p.Code != "ABC-456" || p.Part != 2 {
		t.Fatalf("ParseCodeFromRelPath bare numeric 02 = (%+v, %v), want ABC-456 part 2", p, ok)
	}
}
