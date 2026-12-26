package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271256116742320,
		Description: "create cities",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			// A starter set of cities and regencies.
			for _, query := range []string{
				`CREATE TABLE cities (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, province_id UUID NOT NULL REFERENCES provinces (id) ON UPDATE CASCADE
					, name text NOT NULL
				)`,
				`INSERT INTO cities (province_id, name)
				SELECT p.id, v.name FROM (VALUES
				 ('11','KOTA BANDA ACEH'),('11','KOTA LHOKSEUMAWE'),
				 ('12','KOTA MEDAN'),('12','KOTA PEMATANGSIANTAR'),('12','KABUPATEN TOBA'),('12','KABUPATEN DELI SERDANG'),('12','KABUPATEN SAMOSIR'),('12','KABUPATEN TAPANULI UTARA'),('12','KOTA BINJAI'),
				 ('13','KOTA PADANG'),('13','KOTA BUKITTINGGI'),('14','KOTA PEKANBARU'),('14','KOTA DUMAI'),('15','KOTA JAMBI'),
				 ('16','KOTA PALEMBANG'),('17','KOTA BENGKULU'),('18','KOTA BANDAR LAMPUNG'),('19','KOTA PANGKAL PINANG'),
				 ('21','KOTA BATAM'),('21','KOTA TANJUNG PINANG'),
				 ('31','KOTA JAKARTA PUSAT'),('31','KOTA JAKARTA SELATAN'),('31','KOTA JAKARTA BARAT'),('31','KOTA JAKARTA TIMUR'),('31','KOTA JAKARTA UTARA'),
				 ('32','KOTA BANDUNG'),('32','KOTA BOGOR'),('32','KOTA BEKASI'),('32','KOTA DEPOK'),('32','KABUPATEN BANDUNG'),
				 ('33','KOTA SEMARANG'),('33','KOTA SURAKARTA'),('34','KOTA YOGYAKARTA'),('34','KABUPATEN SLEMAN'),
				 ('35','KOTA SURABAYA'),('35','KOTA MALANG'),('36','KOTA TANGERANG'),('36','KOTA TANGERANG SELATAN'),('36','KOTA SERANG'),
				 ('51','KOTA DENPASAR'),('51','KABUPATEN BADUNG'),('52','KOTA MATARAM'),('53','KOTA KUPANG'),
				 ('61','KOTA PONTIANAK'),('62','KOTA PALANGKA RAYA'),('63','KOTA BANJARMASIN'),('64','KOTA SAMARINDA'),('64','KOTA BALIKPAPAN'),('65','KABUPATEN BULUNGAN'),
				 ('71','KOTA MANADO'),('72','KOTA PALU'),('73','KOTA MAKASSAR'),('74','KOTA KENDARI'),('75','KOTA GORONTALO'),('76','KABUPATEN MAMUJU'),
				 ('81','KOTA AMBON'),('82','KOTA TERNATE'),('91','KOTA JAYAPURA'),('92','KABUPATEN MANOKWARI'),('93','KABUPATEN MERAUKE'),
				 ('94','KABUPATEN NABIRE'),('95','KABUPATEN JAYAWIJAYA'),('96','KOTA SORONG')
				) AS v(province_code, name) JOIN provinces p ON p.code = v.province_code ORDER BY v.province_code, v.name`,
			} {
				if _, err = tx.Exec(ctx, query); err != nil {
					helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
					return
				}
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE cities"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
