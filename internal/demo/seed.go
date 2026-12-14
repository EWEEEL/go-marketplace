// Package demo installs the example listings once, on explicit opt-in.
package demo

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/EWEEEL/go-marketplace/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed catalog.png
var sheet []byte

var items = []struct {
	title, description string
	category           int32
	rubles             int64
}{
	{"Плёночный фотоаппарат 35 мм", "Механическая камера в металлическом корпусе. Объектив и ремешок в комплекте.", 5, 12500},
	{"Настольная лампа «Гриб»", "Оранжевая лампа с полукруглым плафоном. Подойдёт для небольшого письменного стола.", 2, 2800},
	{"Беспроводные наушники", "Полноразмерные наушники с мягкими амбушюрами. В комплекте кабель зарядки.", 1, 8900},
	{"Кресло с деревянными подлокотниками", "Каркас из дерева, обивка из зелёного велюра. Самовывоз.", 2, 15400},
	{"Синий городской рюкзак", "Внутри отделение для ноутбука. Два наружных кармана и регулируемые лямки.", 3, 3200},
	{"Проигрыватель винила", "Проигрыватель в деревянном корпусе. Можно послушать перед покупкой.", 1, 17900},
	{"Кроссовки, размер 41", "Светлые кроссовки с замшевыми вставками. Длина стельки 26,5 см.", 3, 4600},
	{"Механическая клавиатура", "Компактная проводная клавиатура с заменяемыми колпачками клавиш.", 1, 5900},
	{"Керамический кувшин и кружка", "Глазурованная керамика ручной работы. Продаю комплектом.", 2, 1850},
}

func Seed(ctx context.Context, pool *pgxpool.Pool, b *storage.Bucket) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := db.New(tx)
	const email = "demo@example.invalid"
	if _, err = q.FindUser(ctx, email); err == nil {
		return nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	user, err := q.CreateUser(ctx, db.CreateUserParams{Email: email, Username: "Команда LABS", PasswordHash: "disabled"})
	if err != nil {
		return err
	}
	atlas, err := png.Decode(bytes.NewReader(sheet))
	if err != nil {
		return err
	}
	tiles := atlas.(interface {
		SubImage(image.Rectangle) image.Image
	})
	width, height := atlas.Bounds().Dx(), atlas.Bounds().Dy()
	for i := len(items) - 1; i >= 0; i-- {
		p := items[i]
		id, err := q.CreateProduct(ctx, db.CreateProductParams{Title: p.title, Description: p.description, CategoryID: p.category, PriceKopecks: p.rubles * 100, SellerID: user.ID})
		if err != nil {
			return err
		}
		col, row := i%3, i/3
		bounds := image.Rect(width*col/3+2, height*row/3+2, width*(col+1)/3-2, height*(row+1)/3-2)
		var buf bytes.Buffer
		if err = jpeg.Encode(&buf, tiles.SubImage(bounds), &jpeg.Options{Quality: 93}); err != nil {
			return err
		}
		key := fmt.Sprintf("demo/%d.jpg", i)
		if err = b.Put(ctx, key, "image/jpeg", buf.Bytes()); err != nil {
			return err
		}
		if _, err = q.CreateImage(ctx, db.CreateImageParams{ProductID: id, ObjectKey: key, ContentType: "image/jpeg", SizeBytes: int64(buf.Len())}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
