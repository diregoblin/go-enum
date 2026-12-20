package generator

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNullableJSONIntegerPrecision(t *testing.T) {
	dir := t.TempDir()
	write := func(name, contents string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600))
	}
	generate := func(name, source string, options ...Option) {
		t.Helper()
		write(name+".go", source)
		g := NewGenerator(append(options, WithMarshal())...)
		output, err := g.GenerateFromFile(filepath.Join(dir, name+".go"))
		require.NoError(t, err)
		write(name+"_enum.go", string(output))
	}

	write("go.mod", "module precision\n\ngo 1.26.0\n")
	generate("signed", `package precision
// ENUM(First=9007199254740992, Second, Negative=-9007199254740993, Max=9223372036854775807)
type ID int64
`, WithSQLNullInt(), WithSQLNullStr(), WithNoParse())
	generate("mixed", `package precision
// ENUM(First=9007199254740992, Second)
type Label string
// ENUM(Zero, One)
type Counter uint64
type Word uint64
// ENUM(Zero, One)
type Custom Word
`, WithSQLNullInt())

	write("precision_test.go", `package precision

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"testing"
)

func TestIDs(t *testing.T) {
	for raw, want := range map[string]ID{
		"9007199254740992": IDFirst,
		"9007199254740993": IDSecond,
		"-9007199254740993": IDNegative,
		"9223372036854775807": IDMax,
		"-9223372036854775808": math.MinInt64,
		"\"Second\"": IDSecond,
		"1.5": 1,
		"2e2": 200,
	} {
		var got NullID
		err := json.Unmarshal([]byte(raw), &got)
		db, dbErr := got.Value()
		if err != nil || !got.Set || !got.Valid || got.ID != want || dbErr != nil || db != int64(want) {
			t.Errorf("decode %s: ID=%d Set=%v Valid=%v err=%v SQL=(%v, %v), want %d", raw, got.ID, got.Set, got.Valid, err, db, dbErr, want)
		}
	}
	var alt NullIDStr
	if err := alt.UnmarshalJSON([]byte(" 9007199254740993\n")); err != nil || alt.ID != IDSecond {
		t.Errorf("NullIDStr: ID=%d err=%v, want %d", alt.ID, err, IDSecond)
	}
	var label NullLabel
	if err := json.Unmarshal([]byte("9007199254740993"), &label); err != nil || !label.Valid || label.Label != LabelSecond {
		t.Errorf("label=%q err=%v, want %q", label.Label, err, LabelSecond)
	}
	var counter NullCounter
	var custom NullCustom
	for _, dst := range []any{&counter, &custom} {
		if err := json.Unmarshal([]byte("18446744073709551615"), dst); err != nil {
			t.Errorf("%T: %v", dst, err)
		}
	}
	if counter.Counter != math.MaxUint64 || custom.Custom != math.MaxUint64 {
		t.Errorf("unsigned: got %d and %d, want MaxUint64", counter.Counter, custom.Custom)
	}
}

func TestInvalidIDs(t *testing.T) {
	got := NewNullID(IDFirst)
	for _, raw := range []string{"9223372036854775808", "-9223372036854775809"} {
		if err := json.Unmarshal([]byte(raw), &got); !errors.Is(err, strconv.ErrRange) || got.Valid || !got.Set {
			t.Errorf("%s: %+v err=%v, want invalid and ErrRange", raw, got, err)
		}
	}
	if err := json.Unmarshal([]byte("null"), &got); err != nil || got.Valid || !got.Set {
		t.Errorf("null: %+v err=%v", got, err)
	}
}
`)
	cmd := exec.Command("go", "test", "-count=1", "./...")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)
}
