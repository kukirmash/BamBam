package review

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"testing"
	"time"

	"bambam/internal/domain/tour"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestPublication проверяет условия публикации и границы оценки.
func TestPublication(t *testing.T) {
	for _, tc := range []struct {
		status  tour.Status
		present bool
		rating  int
		want    error
	}{
		{tour.Interrupted, true, 5, ErrStatus},
		{tour.Planned, true, 5, ErrStatus},
		{tour.Completed, false, 4, ErrAbsent},
		{tour.Completed, true, 0, ErrRating},
		{tour.Completed, true, 6, ErrRating},
		{tour.Completed, true, 1, nil},
		{tour.Completed, true, 5, nil},
	} {
		_, err := Publish(uuid.New(), uuid.New(), tc.status, tc.present, Changes{Rating: &tc.rating}, time.Now())
		if !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

// ------------------------------------------------------------------------------
// TestReviewEdit проверяет авторство, размер вложения и сохранение исходной версии при ошибке.
func TestReviewEdit(t *testing.T) {
	client := uuid.New()
	item, err := Publish(client, uuid.New(), tour.Completed, true, Changes{Rating: new(4)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = item.Edit(uuid.New(), Changes{Rating: new(5)}, false); !errors.Is(err, ErrAuthor) {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err = jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, MaxPhotoSize+1)
	copy(data, buf.Bytes())
	atLimit := data[:MaxPhotoSize]
	if err = item.Edit(client, Changes{Photo: &atLimit}, false); err != nil {
		t.Fatal(err)
	}
	s := item.Snapshot()
	if s.PhotoType != "image/jpeg" || s.Rating != 4 {
		t.Fatal(s)
	}
	if err = item.Edit(client, Changes{Rating: new(1), Photo: &data}, false); !errors.Is(err, ErrSize) {
		t.Fatal(err)
	}
	fake := []byte("file.jpg")
	if err = item.Edit(client, Changes{Photo: &fake}, false); !errors.Is(err, ErrFormat) {
		t.Fatal(err)
	}
	if item.Snapshot() != s {
		t.Fatal("failed update changed review")
	}
}
