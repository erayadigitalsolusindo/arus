package sales

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"aciraba/internal/erapay"
)

// codeEraPayNotPaid: pembayaran QRIS EraPay di nota belum lunas / tidak cocok / sudah dipakai nota lain.
const codeEraPayNotPaid = "ERAPAY_NOT_PAID"

// PayVerifier memeriksa pembayaran yang bukti lunasnya ada di sistem lain (QRIS EraPay). Diimplementasikan erapay.Service.
type PayVerifier interface {
	// FetchStatuses menanyakan status charge yang belum final ke EraPay; WAJIB dipanggil di luar transaksi DB.
	FetchStatuses(ctx context.Context, tenant uuid.UUID, chargeIDs []uuid.UUID) (map[uuid.UUID]erapay.Payment, error)
	// VerifyPayment: force=true mengizinkan charge berstatus pending/unknown (belum ada keputusan akhir) → pending=true;
	// inilah mode "perlu dicek EraPay". isEra=false bila methodID bukan metode yang dikelola verifier (abaikan).
	VerifyPayment(ctx context.Context, tx pgx.Tx, tenant, methodID uuid.UUID, ref string, amount decimal.Decimal, reuseSale *uuid.UUID, force bool, polled map[uuid.UUID]erapay.Payment) (chargeID uuid.UUID, isEra bool, pending bool, err error)
	LinkPayment(ctx context.Context, tx pgx.Tx, tenant, chargeID, saleID uuid.UUID) error
	// SettleChargeTx menyimpan hasil FetchStatuses ke satu charge dan mengembalikan statusnya (untuk penjadwal rekonsiliasi).
	SettleChargeTx(ctx context.Context, tx pgx.Tx, tenant, chargeID uuid.UUID, polled map[uuid.UUID]erapay.Payment) (string, error)
}

// WithPayVerifier memasang pemeriksa pembayaran QRIS EraPay.
func (s *Service) WithPayVerifier(v PayVerifier) *Service {
	s.payVerifier = v
	return s
}

// pollExternalPayments mengambil status terbaru pembayaran QRIS di nota, sebelum transaksi penyimpanan dibuka. Mode force
// tidak menghubungi penyedia.
func (s *Service) pollExternalPayments(ctx context.Context, tenant uuid.UUID, n norm) (map[uuid.UUID]erapay.Payment, error) {
	if s.payVerifier == nil || n.forceEraPay {
		return map[uuid.UUID]erapay.Payment{}, nil
	}
	ids := []uuid.UUID{}
	for _, p := range n.payments {
		if id, err := uuid.Parse(p.refNo); err == nil {
			ids = append(ids, id)
		}
	}
	return s.payVerifier.FetchStatuses(ctx, tenant, ids)
}

// verifyExternalPayments mengembalikan charge (indeks pembayaran -> id charge) yang harus ditautkan ke nota setelah
// tersimpan, dan `pending` = ada pembayaran EraPay yang diizinkan karena force namun belum lunas (nota harus berflag
// `erapay_pending` dan pemakaian PIN dicatat). Charge yang tak sah menjadi FieldErrors; galat lain dikembalikan apa adanya.
func (s *Service) verifyExternalPayments(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, n norm, reuseSale *uuid.UUID) (map[int]uuid.UUID, bool, error) {
	if s.payVerifier == nil {
		return nil, false, nil
	}
	var out map[int]uuid.UUID
	gotPending := false
	for i, p := range n.payments {
		if p.methodID == nil {
			continue
		}
		id, isEra, pending, err := s.payVerifier.VerifyPayment(ctx, tx, tenant, *p.methodID, p.refNo, p.amount, reuseSale, n.forceEraPay, n.eraPolled)
		switch {
		case errors.Is(err, erapay.ErrChargeNotOK):
			return nil, false, FieldErrors{fmt.Sprintf("payments.%d.ref_no", i): codeEraPayNotPaid}
		case err != nil:
			return nil, false, err
		case !isEra:
			continue
		}
		if out == nil {
			out = map[int]uuid.UUID{}
		}
		out[i] = id
		if pending {
			gotPending = true
		}
	}
	return out, gotPending, nil
}

func (s *Service) linkExternalPayments(ctx context.Context, tx pgx.Tx, tenant, saleID uuid.UUID, charges map[int]uuid.UUID) error {
	for _, id := range charges {
		if err := s.payVerifier.LinkPayment(ctx, tx, tenant, id, saleID); err != nil {
			return err
		}
	}
	return nil
}
