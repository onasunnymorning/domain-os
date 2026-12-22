package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func historyApplication(id, status string) GTLDApplication {
	return GTLDApplication{ApplicationID: id, Name: "accounting", Applicant: "Glass Emotion, LLC", Type: "New gTLD", Status: status, ProcessingStage: "String Evaluation Processing"}
}

func historyUpload(t *testing.T, at time.Time, apps ...GTLDApplication) *GTLDApplicationSet {
	t.Helper()
	set, err := NewGTLDApplicationSet(apps, 0, nil, "applications.csv", at)
	require.NoError(t, err)
	return set
}

func TestNewGTLDApplicationObservation(t *testing.T) {
	at := time.Date(2026, 12, 19, 10, 0, 0, 123456789, time.FixedZone("CET", 3600))
	state := historyApplication("GEL2647T-T42189", "Active").ObservedState()

	o, err := NewGTLDApplicationObservation(" GEL2647T-T42189 ", state, at, at.Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, "GEL2647T-T42189", o.ApplicationID)
	assert.Equal(t, time.Date(2026, 12, 19, 9, 0, 0, 123456000, time.UTC), o.ObservedAt, "UTC, to the microsecond")
	assert.Equal(t, "Active", o.Status)

	for name, build := range map[string]func() (*GTLDApplicationObservation, error){
		"no application ID": func() (*GTLDApplicationObservation, error) {
			return NewGTLDApplicationObservation(" ", state, at, at)
		},
		"no status": func() (*GTLDApplicationObservation, error) {
			return NewGTLDApplicationObservation("A", GTLDApplicationState{Name: "accounting"}, at, at)
		},
		"no time": func() (*GTLDApplicationObservation, error) {
			return NewGTLDApplicationObservation("A", state, time.Time{}, at)
		},
		"ends before it starts": func() (*GTLDApplicationObservation, error) {
			return NewGTLDApplicationObservation("A", state, at, at.Add(-time.Second))
		},
	} {
		_, err := build()
		assert.ErrorIs(t, err, ErrGTLDApplicationObservationInvalid, name)
	}
}

func TestPlanGTLDApplicationObservations(t *testing.T) {
	t1 := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	observed := func(a GTLDApplication, from, to time.Time) GTLDApplicationObservation {
		return GTLDApplicationObservation{ApplicationID: a.ApplicationID, GTLDApplicationState: a.ObservedState(), ObservedAt: from, LastObservedAt: to}
	}
	a, b, c := historyApplication("A", "Active"), historyApplication("B", "Active"), historyApplication("C", "Active")

	t.Run("a first upload opens an observation of every application", func(t *testing.T) {
		plan, err := PlanGTLDApplicationObservations(nil, time.Time{}, nil, historyUpload(t, t1, b, a))
		require.NoError(t, err)
		assert.True(t, plan.PreviousAt.IsZero())
		assert.Empty(t, plan.Seed)
		assert.Empty(t, plan.Extend)
		assert.Equal(t, []GTLDApplicationObservation{observed(a, t1, t1), observed(b, t1, t1)}, plan.Open)
	})

	t.Run("the same upload again extends and opens nothing", func(t *testing.T) {
		plan, err := PlanGTLDApplicationObservations([]GTLDApplication{a, b}, t1, []GTLDApplicationObservation{observed(a, t1, t1), observed(b, t1, t1)}, historyUpload(t, t2, a, b))
		require.NoError(t, err)
		assert.Empty(t, plan.Seed)
		assert.Empty(t, plan.Open)
		assert.Equal(t, []string{"A", "B"}, plan.Extend)
		assert.Equal(t, t1, plan.PreviousAt)
		assert.Equal(t, t2, plan.At)
	})

	t.Run("a changed status opens an observation and leaves the old one", func(t *testing.T) {
		withdrawn := historyApplication("A", "Withdrawn")
		plan, err := PlanGTLDApplicationObservations([]GTLDApplication{a, b}, t1, []GTLDApplicationObservation{observed(a, t1, t1), observed(b, t1, t1)}, historyUpload(t, t2, withdrawn, b))
		require.NoError(t, err)
		assert.Empty(t, plan.Seed)
		assert.Equal(t, []GTLDApplicationObservation{observed(withdrawn, t2, t2)}, plan.Open)
		assert.Equal(t, []string{"B"}, plan.Extend)
	})

	t.Run("every observed field counts, and no other", func(t *testing.T) {
		for _, change := range []func(*GTLDApplication){
			func(x *GTLDApplication) { x.Name = "accountants" },
			func(x *GTLDApplication) { x.ULabel = "x" },
			func(x *GTLDApplication) { x.Applicant = "Glass Emotion LLC" },
			func(x *GTLDApplication) { x.Type = "Replacement String" },
			func(x *GTLDApplication) { x.ProcessingStage = "Contracting" },
		} {
			changed := a
			change(&changed)
			plan, err := PlanGTLDApplicationObservations([]GTLDApplication{a}, t1, []GTLDApplicationObservation{observed(a, t1, t1)}, historyUpload(t, t2, changed))
			require.NoError(t, err)
			assert.Len(t, plan.Open, 1)
		}
		elsewhere := a
		elsewhere.Location, elsewhere.Region, elsewhere.Labels, elsewhere.Brand = "US", "NA", []string{"Change Request"}, true
		plan, err := PlanGTLDApplicationObservations([]GTLDApplication{a}, t1, []GTLDApplicationObservation{observed(a, t1, t1)}, historyUpload(t, t2, elsewhere))
		require.NoError(t, err)
		assert.Empty(t, plan.Open, "a field Explore does not show is not an observed change")
		assert.Equal(t, []string{"A"}, plan.Extend)
	})

	t.Run("an application the upload does not list is left alone, and one that returns opens anew", func(t *testing.T) {
		plan, err := PlanGTLDApplicationObservations([]GTLDApplication{a, b}, t1, []GTLDApplicationObservation{observed(a, t1, t1), observed(b, t1, t1)}, historyUpload(t, t2, a))
		require.NoError(t, err)
		assert.Empty(t, plan.Open)
		assert.Equal(t, []string{"A"}, plan.Extend, "B is in neither list: its observation ends where it was")

		t3 := t2.Add(time.Hour)
		back, err := PlanGTLDApplicationObservations([]GTLDApplication{a}, t2, []GTLDApplicationObservation{observed(a, t1, t2), observed(b, t1, t1)}, historyUpload(t, t3, a, b))
		require.NoError(t, err)
		assert.Equal(t, []GTLDApplicationObservation{observed(b, t3, t3)}, back.Open, "the same state after an upload without it is a new observation: the gap is kept")
		assert.Equal(t, []string{"A"}, back.Extend)
	})

	t.Run("applications stored before observations were kept are seeded at the stored upload's time", func(t *testing.T) {
		withdrawn := historyApplication("A", "Withdrawn")
		plan, err := PlanGTLDApplicationObservations([]GTLDApplication{a, b, c}, t1, []GTLDApplicationObservation{observed(c, t1, t1)}, historyUpload(t, t2, withdrawn, b, c))
		require.NoError(t, err)
		assert.Equal(t, []GTLDApplicationObservation{observed(a, t1, t1), observed(b, t1, t1)}, plan.Seed)
		assert.Equal(t, []GTLDApplicationObservation{observed(withdrawn, t2, t2)}, plan.Open)
		assert.Equal(t, []string{"B", "C"}, plan.Extend)
	})

	t.Run("an upload older than the stored one is refused, one at the same instant is not", func(t *testing.T) {
		_, err := PlanGTLDApplicationObservations([]GTLDApplication{a}, t2, nil, historyUpload(t, t1, a))
		assert.ErrorIs(t, err, ErrReferenceOutOfOrder)
		_, err = PlanGTLDApplicationObservations([]GTLDApplication{a}, t2, nil, historyUpload(t, t2, a))
		assert.NoError(t, err)
		_, err = PlanGTLDApplicationObservations(nil, time.Time{}, nil, &GTLDApplicationSet{Applications: []GTLDApplication{a}})
		assert.ErrorIs(t, err, ErrGTLDApplicationObservationInvalid, "an upload with no time")
	})
}

func TestNewIANARegistrarName(t *testing.T) {
	at := time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC)
	n, err := NewIANARegistrarName(1, IANARegistrarNameState{Name: "Reserved", Status: IANARegistrarStatusReserved}, at, at)
	require.NoError(t, err)
	assert.Equal(t, IANARegistrarStatusReserved, n.Status, "a Reserved entry is kept like any other")

	_, err = NewIANARegistrarName(0, IANARegistrarNameState{}, at, at)
	assert.NoError(t, err, "whatever the list has is kept")
	_, err = NewIANARegistrarName(146, IANARegistrarNameState{Name: "GoDaddy.com, LLC"}, time.Time{}, at)
	assert.ErrorIs(t, err, ErrIANARegistrarNameInvalid)
	_, err = NewIANARegistrarName(146, IANARegistrarNameState{Name: "GoDaddy.com, LLC"}, at, at.Add(-time.Minute))
	assert.ErrorIs(t, err, ErrIANARegistrarNameInvalid)
}

func TestPlanIANARegistrarNames(t *testing.T) {
	t1 := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	rar := func(id int, name string, status IANARegistrarStatus) *IANARegistrar {
		return &IANARegistrar{GurID: id, Name: name, Status: status, RdapURL: "https://rdap.example/"}
	}
	period := func(r *IANARegistrar, from, to time.Time) IANARegistrarName {
		return IANARegistrarName{GurID: r.GurID, IANARegistrarNameState: IANARegistrarNameState{Name: r.Name, Status: r.Status}, FirstSeen: from, LastSeen: to}
	}
	list := func(at time.Time, rars ...*IANARegistrar) *IANARegistrarSet {
		return &IANARegistrarSet{Registrars: rars, GeneratedAt: at.Add(-time.Hour), FetchedAt: at, URL: "test"}
	}
	reserved := rar(1, "Reserved", IANARegistrarStatusReserved)
	dynadot := rar(472, "Dynadot, LLC", IANARegistrarStatusAccredited)
	godaddy := rar(146, "GoDaddy.com, LLC", IANARegistrarStatusAccredited)

	t.Run("a rename opens a period, a status change too, a new RDAP URL does not", func(t *testing.T) {
		renamed := rar(472, "Dynadot Inc", IANARegistrarStatusAccredited)
		terminated := rar(146, "GoDaddy.com, LLC", IANARegistrarStatusTerminated)
		moved := rar(1, "Reserved", IANARegistrarStatusReserved)
		moved.RdapURL = "https://elsewhere.example/"
		stored := []*IANARegistrar{reserved, godaddy, dynadot}
		recorded := []IANARegistrarName{period(reserved, t1, t1), period(godaddy, t1, t1), period(dynadot, t1, t1)}
		plan, err := PlanIANARegistrarNames(stored, t1, recorded, list(t2, moved, terminated, renamed))
		require.NoError(t, err)
		assert.Empty(t, plan.Seed)
		assert.Equal(t, []IANARegistrarName{period(terminated, t2, t2), period(renamed, t2, t2)}, plan.Open)
		assert.Equal(t, []int{1}, plan.Extend)
	})

	t.Run("an unchanged list opens nothing", func(t *testing.T) {
		stored := []*IANARegistrar{reserved, godaddy}
		plan, err := PlanIANARegistrarNames(stored, t1, []IANARegistrarName{period(reserved, t1, t1), period(godaddy, t1, t1)}, list(t2, godaddy, reserved))
		require.NoError(t, err)
		assert.Empty(t, plan.Seed)
		assert.Empty(t, plan.Open)
		assert.Equal(t, []int{1, 146}, plan.Extend)
	})

	t.Run("a directory stored before names were kept is seeded, a Reserved entry included", func(t *testing.T) {
		renamed := rar(1, "Reserved by IANA", IANARegistrarStatusReserved)
		plan, err := PlanIANARegistrarNames([]*IANARegistrar{reserved, godaddy}, t1, nil, list(t2, renamed, godaddy))
		require.NoError(t, err)
		assert.Equal(t, []IANARegistrarName{period(reserved, t1, t1), period(godaddy, t1, t1)}, plan.Seed)
		assert.Equal(t, []IANARegistrarName{period(renamed, t2, t2)}, plan.Open)
		assert.Equal(t, []int{146}, plan.Extend)
	})

	t.Run("a directory that cannot be dated seeds nothing", func(t *testing.T) {
		plan, err := PlanIANARegistrarNames([]*IANARegistrar{godaddy}, time.Time{}, nil, list(t2, godaddy))
		require.NoError(t, err)
		assert.Empty(t, plan.Seed)
		assert.Empty(t, plan.Extend)
		assert.Equal(t, []IANARegistrarName{period(godaddy, t2, t2)}, plan.Open)
	})

	t.Run("a list fetched before the stored one was last fetched is refused", func(t *testing.T) {
		_, err := PlanIANARegistrarNames([]*IANARegistrar{godaddy}, t2, nil, list(t1, godaddy))
		assert.ErrorIs(t, err, ErrReferenceOutOfOrder)
		_, err = PlanIANARegistrarNames(nil, time.Time{}, nil, &IANARegistrarSet{Registrars: []*IANARegistrar{godaddy}})
		assert.ErrorIs(t, err, ErrIANARegistrarNameInvalid)
	})
}

func TestIANARegistrarNameAt(t *testing.T) {
	day := func(month time.Month, d int) time.Time { return time.Date(2026, month, d, 3, 0, 0, 0, time.UTC) }
	state := func(name string) IANARegistrarNameState {
		return IANARegistrarNameState{Name: name, Status: IANARegistrarStatusAccredited}
	}
	old := IANARegistrarName{GurID: 472, IANARegistrarNameState: state("Dynadot, LLC"), FirstSeen: day(6, 10), LastSeen: day(8, 14)}
	renamed := IANARegistrarName{GurID: 472, IANARegistrarNameState: state("Dynadot Inc"), FirstSeen: day(8, 15), LastSeen: day(10, 1)}
	periods := []IANARegistrarName{renamed, old}

	_, _, ok := IANARegistrarNameAt(nil, day(7, 1))
	assert.False(t, ok, "no periods, no name")

	for _, c := range []struct {
		at   time.Time
		name string
		seen bool
		why  string
	}{
		{day(7, 31), "Dynadot, LLC", true, "inside the first period"},
		{day(6, 10), "Dynadot, LLC", true, "at its first sighting"},
		{day(8, 14), "Dynadot, LLC", true, "at its last sighting"},
		{day(8, 15), "Dynadot Inc", true, "from the rename on"},
		{day(1, 1), "Dynadot, LLC", false, "before any name was kept: the earliest known, not seen then"},
		{day(11, 30), "Dynadot Inc", false, "after the last sighting: the last known, not seen then"},
	} {
		name, seen, ok := IANARegistrarNameAt(periods, c.at)
		require.True(t, ok)
		assert.Equal(t, c.name, name.Name, c.why)
		assert.Equal(t, c.seen, seen, c.why)
	}

	july, err := NewReportMonth(2026, time.July)
	require.NoError(t, err)
	name, seen, ok := IANARegistrarNameIn(periods, july)
	require.True(t, ok)
	assert.Equal(t, "Dynadot, LLC", name.Name, "a July report is shown under July's name")
	assert.True(t, seen)

	august, err := NewReportMonth(2026, time.August)
	require.NoError(t, err)
	name, _, _ = IANARegistrarNameIn(periods, august)
	assert.Equal(t, "Dynadot Inc", name.Name, "the name at the month's end, which is when a report counts")

	december, err := NewReportMonth(2026, time.December)
	require.NoError(t, err)
	name, seen, _ = IANARegistrarNameIn(periods, december)
	assert.Equal(t, "Dynadot Inc", name.Name)
	assert.False(t, seen)
}
