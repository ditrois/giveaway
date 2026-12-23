package tests

import (
	"net/url"
	"testing"
)

func TestIndonesianInterfaceAndErrors(t *testing.T) {
	c := newWorkspace(t)
	c.Get("/login").AssertOK().AssertHeader("Content-Language", "id").AssertSeeHTML(`<html lang="id">`).AssertSee("Kata sandi bersama")
	c.Post("/login", url.Values{"member": {"jyo"}, "password": {"salah"}}).AssertUnprocessable().AssertSee("pastikan kata sandi bersama sudah benar")
	c.Get("/tidak-ada").AssertNotFound().AssertSee("Halaman tidak ditemukan").AssertDontSee("Not Found")
	c.Get("/up").AssertOK().AssertSee("Sistem aktif")
	login(t, c)
	c.Get("/").AssertOK().AssertSee("Pantau program hadiah").AssertSee("Dibuka").AssertSee("Situs web").AssertSee("Elektronik").AssertDontSee("Electronics")
	c.Get("/taxonomy").AssertOK().AssertSee("Kategori dan label").AssertSee("Uang tunai dan voucer")
	c.Get("/giveaways/new").AssertOK().AssertSee("Simpan program").AssertSee("Batas waktu pendaftaran")
	c.WithHeader("Sec-Fetch-Site", "cross-site").Post("/tasks/1", nil).AssertStatus(419).AssertSee("Formulir sudah kedaluwarsa")
}
