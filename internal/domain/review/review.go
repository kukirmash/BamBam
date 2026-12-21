package review

import (
	"errors"
	"strings"
	"time"

	"bambam/internal/domain/media"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// MaxPhotoSize ограничивает размер одного вложения по ФТ-54.3.
const MaxPhotoSize = media.MaxPhotoSize

// ------------------------------------------------------------------------------
// Ошибки публикации и изменения отзыва.
var (
	ErrNotFound  = errors.New("отзыв не найден")
	ErrDuplicate = errors.New("вы уже опубликовали отзыв об этой экскурсии")
	ErrStatus    = errors.New("отзыв доступен только для проведённой экскурсии")
	ErrAbsent    = errors.New("присутствие клиента на экскурсии не подтверждено")
	ErrRating    = errors.New("оценка должна быть целым числом от 1 до 5")
	ErrFormat    = media.ErrFormat
	ErrSize      = media.ErrSize
	ErrInput     = errors.New("проверьте параметры отзыва")
	ErrAuthor    = errors.New("изменять отзыв может только автор")
)

// ------------------------------------------------------------------------------
// State описывает опубликованный отзыв без содержимого файла.
type State struct {
	ID, TourID, ClientID uuid.UUID
	Rating               int
	Text, PhotoType      string
	PublishedAt          time.Time
}

// ------------------------------------------------------------------------------
// Review защищает авторство, связь с экскурсией и дату публикации.
type Review struct{ state State }

// ------------------------------------------------------------------------------
// Changes содержит только редактируемые поля. Пустое вложение снимает фотографию.
type Changes struct {
	Rating *int
	Text   *string
	Photo  *[]byte
}

// ------------------------------------------------------------------------------
// Publish проверяет статус экскурсии и подтверждённую явку непосредственно перед записью.
func Publish(client, trip uuid.UUID, status tour.Status, present bool, in Changes, now time.Time) (Review, error) {
	if client == uuid.Nil || trip == uuid.Nil || now.IsZero() {
		return Review{}, ErrInput
	}
	if status != tour.Completed {
		return Review{}, ErrStatus
	}
	if !present {
		return Review{}, ErrAbsent
	}
	r := Review{state: State{ID: uuid.New(), ClientID: client, TourID: trip, PublishedAt: now.UTC().Truncate(time.Microsecond)}}
	if err := r.Edit(client, in, true); err != nil {
		return Review{}, err
	}
	return r, nil
}

// ------------------------------------------------------------------------------
// Edit применяет изменения атомарно и проверяет формат файла по содержимому.
func (r *Review) Edit(client uuid.UUID, in Changes, replace bool) error {
	if err := r.CheckAuthor(client); err != nil {
		return err
	}
	if in == (Changes{}) {
		return ErrInput
	}
	s := r.state
	if replace {
		s.Rating = 0
		s.Text = ""
		s.PhotoType = ""
	}
	if in.Rating != nil {
		s.Rating = *in.Rating
	}
	if s.Rating < 1 || s.Rating > 5 {
		return ErrRating
	}
	if in.Text != nil {
		s.Text = strings.TrimSpace(*in.Text)
	}
	if in.Photo != nil {
		data := *in.Photo
		s.PhotoType = ""
		if len(data) > 0 {
			mime, err := media.PhotoType(data)
			if err != nil {
				return err
			}
			s.PhotoType = mime
		}
	}
	r.state = s
	return nil
}

// ------------------------------------------------------------------------------
// CheckAuthor защищает отзыв от изменений и удаления другим клиентом.
func (r Review) CheckAuthor(client uuid.UUID) error {
	if client == uuid.Nil || client != r.state.ClientID {
		return ErrAuthor
	}
	return nil
}

// ------------------------------------------------------------------------------
// Restore восстанавливает отзыв из хранилища.
func Restore(s State) Review { s.PublishedAt = s.PublishedAt.UTC(); return Review{state: s} }

// ------------------------------------------------------------------------------
// Snapshot возвращает копию полей отзыва.
func (r Review) Snapshot() State { return r.state }

// ------------------------------------------------------------------------------
// Filter объединяет ограничения списка до применения пагинации.
type Filter struct{ TourID, RouteID, ClientID *uuid.UUID }
