package htmlview

import "testing"

const dragAllocs = 64

func TestADragWithinAParagraphAllocatesAtMostItsBudget(t *testing.T) {
	d := preparedNewsletter(t)
	if _, err := d.Tile(0); err != nil {
		t.Fatal(err)
	}
	if err := d.Press(20, 40, 1, false); err != nil {
		t.Fatal(err)
	}
	ends := [2]float64{300, 400}
	i := 0
	n := testing.AllocsPerRun(20, func() {
		i++
		if err := d.Drag(ends[i%2], 50); err != nil {
			t.Fatal(err)
		}
	})
	if n > dragAllocs {
		t.Errorf("a drag that moves the selection and redraws it allocates %v times, past its budget of %d", n, dragAllocs)
	}
}
