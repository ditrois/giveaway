package bootstrap

import (
	"errors"
	"maps"
	"net/http"

	"go.laravel.com/web"
)

type errorPage struct {
	Status        int
	Title, Detail string
}

func renderError(r *web.Request, err error) *web.Response {
	p := errorPage{Status: web.StatusOf(err), Title: "Permintaan tidak dapat diproses", Detail: "Periksa kembali permintaan Anda, lalu coba lagi."}
	switch p.Status {
	case http.StatusUnauthorized:
		p.Title, p.Detail = "Anda belum masuk", "Masuk terlebih dahulu untuk melanjutkan."
	case http.StatusForbidden:
		p.Title, p.Detail = "Akses ditolak", "Anda tidak memiliki izin untuk membuka halaman ini."
	case http.StatusNotFound:
		p.Title, p.Detail = "Halaman tidak ditemukan", "Periksa alamat halaman atau kembali ke katalog."
	case http.StatusMethodNotAllowed:
		p.Title, p.Detail = "Tindakan tidak tersedia", "Buka halaman yang benar untuk melakukan tindakan ini."
	case http.StatusConflict:
		p.Title, p.Detail = "Data sudah berubah", "Muat ulang halaman untuk melihat data terbaru."
	case http.StatusRequestEntityTooLarge:
		p.Title, p.Detail = "Kiriman terlalu besar", "Kurangi ukuran data yang dikirim, lalu coba lagi."
	case 419:
		p.Title, p.Detail = "Formulir sudah kedaluwarsa", "Muat ulang halaman, lalu kirim kembali formulir."
	case http.StatusUnprocessableEntity:
		p.Title, p.Detail = "Isian formulir tidak valid", "Periksa kembali nilai yang dimasukkan, lalu kirim ulang formulir."
	case http.StatusTooManyRequests:
		p.Title, p.Detail = "Terlalu banyak percobaan", "Tunggu sebentar sebelum mencoba lagi."
	default:
		if p.Status >= 500 {
			p.Title, p.Detail = "Terjadi gangguan pada sistem", "Silakan coba lagi nanti."
		}
	}
	res := web.View("error", p)
	if r.ExpectsJSON() {
		res = web.JSON(map[string]string{"message": p.Detail})
	}
	if withStatus, ok := errors.AsType[*web.Error](err); ok {
		maps.Copy(res.Header, withStatus.Header)
	}
	return res.WithStatus(p.Status).WithHeader("Cache-Control", "private, no-store")
}
