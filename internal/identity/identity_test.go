package identity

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
			if got := ValidID(tc.in); got != tc.want {
				t.Fatalf("ValidID(%q) = %v, want %v", tc.in, got, tc.want)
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
	a, err := MediaIDForCode(NamespaceStandard, "MOMO-104")
	if err != nil {
		t.Fatal(err)
	}
	b, err := MediaIDForCode("STD", "momo-104")
	if err != nil {
		t.Fatal(err)
	}
	if a != b || !ValidID(string(a)) {
		t.Fatalf("expected identical valid deterministic MediaIDs, got %q and %q", a, b)
	}
	if _, err := MediaIDForCode(NamespaceLocal, "MOMO-104"); err == nil {
		t.Fatal("expected error for local namespace deterministic MediaID")
	}
	l1, l2 := NewLocalMediaID(), NewLocalMediaID()
	if l1 == l2 || !ValidID(string(l1)) || !ValidID(string(l2)) {
		t.Fatalf("expected distinct valid local MediaIDs, got %q and %q", l1, l2)
	}
}

func TestSameTimelineRequiresCompatibleEdition(t *testing.T) {
	mid, _ := MediaIDForCode(NamespaceStandard, "SORA-042")
	std := Edition{EditionID: NewEditionID(), MediaID: mid, Label: "Original", CutKind: CutStandard, DurationMs: 7200_000, PartCount: 1}
	dir := Edition{EditionID: NewEditionID(), MediaID: mid, Label: "Director's Cut", CutKind: CutDirectorsCut, DurationMs: 8040_000, PartCount: 1}
	sameCutCopy := Edition{EditionID: NewEditionID(), MediaID: mid, Label: "Original AV1", CutKind: CutStandard, DurationMs: 7201_000, PartCount: 1}

	if !SameTimeline(std, std) {
		t.Fatal("edition must match itself")
	}
	if SameTimeline(std, dir) {
		t.Fatal("different cuts of same MediaID must not share timeline")
	}
	if !SameTimeline(std, sameCutCopy) {
		t.Fatal("same cut within 3s tolerance should be timeline-compatible")
	}
}
