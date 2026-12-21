// Команда seed загружает учебную базу экскурсионного бюро одним атомарным набором.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"bambam/internal/config"
	"bambam/internal/domain/identity"
	"bambam/internal/repository"
	"bambam/internal/service"
	"bambam/internal/token"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ------------------------------------------------------------------------------
// seed хранит ссылки только на собственные демонстрационные записи.
type seed struct {
	now                                    time.Time
	origin                                 string
	points, routes, buses, guides, drivers []uuid.UUID
	clients                                []identity.User
	access                                 []string
}

// ------------------------------------------------------------------------------
// must останавливает загрузку при первой ошибке, чтобы GORM откатил транзакцию.
func must(err error) {
	if err != nil {
		panic(err)
	}
}

// ------------------------------------------------------------------------------
// jsonText сериализует документ для колонки JSONB.
func jsonText(v any) string { b, err := json.Marshal(v); must(err); return string(b) }

// ------------------------------------------------------------------------------
// main использует локальную базу и действующие ключи приложения.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := repository.Open(cfg.DSN)
	if err != nil {
		log.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	s := seed{now: time.Now().In(time.FixedZone("MSK", 3*3600)).Truncate(time.Second), origin: os.Getenv("DEMO_ORIGIN")}
	if s.origin == "" {
		s.origin = "http://localhost:5173"
	}
	err = db.Transaction(func(tx *gorm.DB) error { return s.load(tx, cfg) })
	if err != nil {
		log.Fatal(err)
	}
	if len(s.access) == 0 {
		fmt.Println("Пример уже загружен. Изменений нет.")
		return
	}
	fmt.Println("Данные добавлены. Тестовые учётные записи:")
	for _, line := range s.access {
		fmt.Println(line)
	}
}

// ------------------------------------------------------------------------------
// load проверяет схему и блокирует повторную загрузку даже при параллельном запуске.
func (s *seed) load(tx *gorm.DB, cfg config.Config) (err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("загрузка отменена: %v", e)
		}
	}()
	must(tx.Exec("SELECT pg_advisory_xact_lock(742967123)").Error)
	var count int64
	must(tx.Table("schema_migrations").Where("version>=13 AND NOT dirty").Count(&count).Error)
	if count != 1 {
		return fmt.Errorf("сначала примените миграции")
	}
	must(tx.Table("change_log").Where("actor='seed:spb-v1'").Count(&count).Error)
	if count != 0 {
		return nil
	}
	must(tx.Exec("SELECT set_config('app.actor','seed:spb-v1',true)").Error)
	ctx := identity.WithActor(context.Background(), "seed:spb-v1")
	s.people(ctx, tx, cfg)
	s.catalog(tx)
	s.trips(ctx, tx)
	return nil
}

// ------------------------------------------------------------------------------
// people регистрирует сотрудников и клиентов со случайными паролями и вымышленными паспортами.
func (s *seed) people(ctx context.Context, tx *gorm.DB, cfg config.Config) {
	jwt, err := token.NewJWTManager(cfg.JWTSecret)
	must(err)
	auth, err := service.NewAuthService(repository.NewAuthRepository(tx), jwt, cfg.PassportKey)
	must(err)
	var admin identity.User
	must(tx.Where("role='ADMIN' AND deleted_at IS NULL").Order("id").First(&admin).Error)
	names := []string{"Вера Лебедева", "Антон Крылов", "Мария Зорина", "Глеб Орлов", "Ольга Соколова", "Павел Рябов", "Сергей Миронов", "Андрей Лавров", "Ирина Ковалева", "Денис Егоров", "Дарья Мельникова", "Вадим Кузнецов", "Полина Смирнова", "Александр Грачёв", "Елена Сафонова", "Кирилл Котов", "Татьяна Михайлова", "Лев Громов", "Марина Крылова", "Артур Гусев", "Ксения Антонова", "Евгений Быков", "Алёна Чернова", "Тимур Беляев", "Светлана Попова", "Ярослав Климов", "Юлия Савельева", "Константин Никитин", "Софья Лукина", "Роман Седов", "Надежда Воронова", "Виктор Карпов", "Юрий Демидов", "Нина Селезнёва", "Алиса Горшкова", "Матвей Ершов", "Галина Макарова", "Артём Гордеев", "Наталья Елисеева", "Илья Зайцев"}
	for i, name := range names {
		first, last, _ := strings.Cut(name, " ")
		email := fmt.Sprintf("spb-%02d@example.test", i+1)
		a := service.Account{FirstName: first, LastName: last, Email: &email, Phone: fmt.Sprintf("+7000555%04d", i+1), Password: rand.Text(), BirthDate: fmt.Sprintf("%d-%02d-%02d", 1973+i*11%28, 1+i*5%12, 1+i*13%27)}
		var u *identity.User
		if i < 8 {
			role := identity.RoleGuide
			if i >= 5 {
				role = identity.RoleDriver
			}
			u, err = auth.CreateStaff(ctx, admin, service.StaffInput{Account: a, Available: new(i != 4), Role: role, HourlyRate: []string{"950", "1100", "850", "1000", "900", "780", "820", "850"}[i]})
			must(err)
			series, number := fmt.Sprintf("00%02d", i), fmt.Sprintf("%06d", 510000+i)
			_, err = auth.EditProfile(ctx, *u, service.ProfileEdit{PassportSeries: &series, PassportNumber: &number})
			must(err)
			if i < 5 {
				s.guides = append(s.guides, u.ID)
			} else {
				s.drivers = append(s.drivers, u.ID)
			}
		} else {
			u, err = auth.Register(ctx, service.ClientInput{Account: a, PassportSeries: fmt.Sprintf("00%02d", i), PassportNumber: fmt.Sprintf("%06d", 510000+i)})
			must(err)
			s.clients = append(s.clients, *u)
		}
		if i == 0 || i == 5 || i == 8 {
			s.access = append(s.access, fmt.Sprintf("%s %s %s %s", u.Role, name, a.Phone, a.Password))
		}
	}
}
