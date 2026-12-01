package store

import (
	"context"

	"reading-log/internal/book"
)

// DemoBooks returns a curated sample library showcasing covers, statuses, ratings, and notes.
func DemoBooks() []book.CreateInput {
	return []book.CreateInput{
		{
			Title:       "Designing Data-Intensive Applications",
			Author:      "Martin Kleppmann",
			TotalPages:  616,
			CurrentPage: 340,
			Status:      book.StatusReading,
			Genre:       "Архитектура",
			Rating:      5,
			CoverURL:    "/covers/architecture.svg",
			Note:        "Глава 7 про транзакции и уровни изоляции — обязательно перечитать примеры с write skew.",
		},
		{
			Title:       "Дюна",
			Author:      "Фрэнк Герберт",
			TotalPages:  688,
			CurrentPage: 688,
			Status:      book.StatusFinished,
			Genre:       "Фантастика",
			Rating:      5,
			CoverURL:    "/covers/cosmos.svg",
			Note:        "Потрясающая проработка экологии Арракиса и политических интриг.",
		},
		{
			Title:       "Чистый код",
			Author:      "Роберт Мартин",
			TotalPages:  464,
			CurrentPage: 464,
			Status:      book.StatusFinished,
			Genre:       "Разработка",
			Rating:      4,
			CoverURL:    "/covers/craft.svg",
			Note:        "Хорошие правила именования и декомпозиции функций, часть примеров на Java устарела.",
		},
		{
			Title:       "Мастер и Маргарита",
			Author:      "Михаил Булгаков",
			TotalPages:  480,
			CurrentPage: 145,
			Status:      book.StatusReading,
			Genre:       "Классика",
			Rating:      5,
			CoverURL:    "/covers/classic.svg",
			Note:        "Перечитываю главы о Ершалаиме — ритм и диалоги невероятно кинематографичны.",
		},
		{
			Title:       "Задача трёх тел",
			Author:      "Лю Цысинь",
			TotalPages:  448,
			CurrentPage: 0,
			Status:      book.StatusPlanned,
			Genre:       "Научная фантастика",
			Rating:      0,
			CoverURL:    "/covers/cosmos.svg",
			Note:        "На очереди на ближайшие выходные.",
		},
	}
}

// SeedDemo inserts missing demo books without duplicating existing titles.
func SeedDemo(ctx context.Context, repo BookRepository) ([]book.Book, error) {
	existing, err := repo.List(ctx, book.ListQuery{})
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(existing))
	for _, b := range existing {
		seen[b.Title] = true
	}

	var added []book.Book
	for _, item := range DemoBooks() {
		if seen[item.Title] {
			continue
		}
		created, err := repo.Create(ctx, item)
		if err != nil {
			return added, err
		}
		added = append(added, created)
	}
	return added, nil
}
