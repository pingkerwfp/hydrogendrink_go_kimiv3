package service

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"hydrogen-drink/water-server/internal/module/product/domain"
	"hydrogen-drink/water-server/internal/module/product/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
)

func mustService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&repo.ProductModel{}, &repo.StoreProductModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return New(repo.NewProductRepo(db)), db
}

func seedProduct(t *testing.T, db *gorm.DB, id uint64, price int64, status int8) {
	t.Helper()
	err := db.Exec(
		"INSERT INTO product (id, name, water_type, volume, price, status, sort, created_at, updated_at) VALUES (?,?,?,500,?,?,0,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
		id, fmt.Sprintf("商品%d", id), id, price, status, // water_type 复用 id: 1热水 2温水 3冷水
	).Error
	if err != nil {
		t.Fatalf("seed product: %v", err)
	}
}

func seedStorePrice(t *testing.T, db *gorm.DB, storeID, productID uint64, price int64, status int8) {
	t.Helper()
	err := db.Exec(
		"INSERT INTO store_product (store_id, product_id, price, status, created_at, updated_at) VALUES (?,?,?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
		storeID, productID, price, status,
	).Error
	if err != nil {
		t.Fatalf("seed store_product: %v", err)
	}
}

func TestResolveForStore(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) (*Service, *gorm.DB) {
		svc, db := mustService(t)
		seedProduct(t, db, 1, 100, domain.StatusOnShelf)      // 热水 1.00元 上架
		seedProduct(t, db, 2, 80, domain.StatusOffShelf)      // 温水 下架
		seedProduct(t, db, 3, 50, domain.StatusOnShelf)       // 冷水 0.50元 上架
		seedStorePrice(t, db, 7, 1, 120, domain.StorePriceOn) // 门店7 热水覆盖价1.20元
		seedStorePrice(t, db, 8, 1, 90, domain.StorePriceOff) // 门店8 热水停售
		return svc, db
	}

	t.Run("无覆盖用平台标准价", func(t *testing.T) {
		svc, _ := setup(t)
		price, wt, vol, tc, err := svc.ResolveForStore(ctx, 1, 1)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if price != 100 || wt != 1 || vol != 500 {
			t.Errorf("got (%d,%d,%d), want (100,1,500)", price, wt, vol)
		}
		if tc != 1 {
			t.Errorf("timesCost = %d, want 1(缺省)", tc)
		}
	})

	t.Run("门店覆盖价优先", func(t *testing.T) {
		svc, _ := setup(t)
		price, _, _, _, err := svc.ResolveForStore(ctx, 7, 1)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if price != 120 {
			t.Errorf("price = %d, want 120", price)
		}
	})

	t.Run("门店停售拒绝下单", func(t *testing.T) {
		svc, _ := setup(t)
		_, _, _, _, err := svc.ResolveForStore(ctx, 8, 1)
		if err != errcode.ErrProductOffShelf {
			t.Fatalf("err = %v, want ErrProductOffShelf", err)
		}
	})

	t.Run("商品下架拒绝下单", func(t *testing.T) {
		svc, _ := setup(t)
		if _, _, _, _, err := svc.ResolveForStore(ctx, 1, 2); err != errcode.ErrProductOffShelf {
			t.Fatalf("err = %v, want ErrProductOffShelf", err)
		}
	})

	t.Run("商品不存在", func(t *testing.T) {
		svc, _ := setup(t)
		if _, _, _, _, err := svc.ResolveForStore(ctx, 1, 99); err != errcode.ErrProductNotFound {
			t.Fatalf("err = %v, want ErrProductNotFound", err)
		}
	})
}

func TestListForStore(t *testing.T) {
	svc, db := mustService(t)
	seedProduct(t, db, 1, 100, domain.StatusOnShelf)
	seedProduct(t, db, 2, 80, domain.StatusOffShelf) // 下架不进列表
	seedProduct(t, db, 3, 50, domain.StatusOnShelf)
	seedStorePrice(t, db, 7, 1, 120, domain.StorePriceOn) // 覆盖价
	seedStorePrice(t, db, 7, 3, 40, domain.StorePriceOff) // 门店停售不进列表

	items, err := svc.ListForStore(context.Background(), 7)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1 (下架与门店停售都应剔除)", len(items))
	}
	if items[0].ProductID != 1 || items[0].Price != 120 {
		t.Errorf("got %+v, want product 1 with override price 120", items[0])
	}
}
