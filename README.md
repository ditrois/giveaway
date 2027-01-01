# Giveaway

A sign-in-only team catalogue for tracking giveaway programs from Instagram and other sources. The source repository is public; the app does not publish your catalogue, make entries on your behalf, or fetch social posts.

The project follows [Gumchord](https://github.com/ditrois/gumchord)'s Laravel Go v0.2.0 + SQLite architecture: routes, handlers, migrations, and server-rendered HTML. The UI and stylesheet are embedded in the executable; no frontend toolchain is necessary.

## Run locally

Install Go **1.27.5** or later, then run from the repo root:

```sh
cp .env.example .env
mkdir -p storage
go run . key:generate
go run . migrate
go run . serve
```

Open [http://127.0.0.1:8517](http://127.0.0.1:8517), choose **Jyo**, **Devi**, **Prema**, or **Ersa**, and enter the value of `GIVEAWAY_SHARED_PASSWORD`. The example uses `password` for loopback development only. For existing setups, add the variable to `.env`, run `go run . migrate`, then restart and sign in again. Existing giveaway records are preserved. The old email-based login is retired.

Sign-in persists in the same browser for **365 days of inactivity** and survives closing the browser and normal app restarts. Each visit renews both the cookie and database session for another 365 days. This application policy overrides older `SESSION_LIFETIME` and `SESSION_EXPIRE_ON_CLOSE` settings. Signing out invalidates the server session immediately. Clearing cookies, private browsing, or changing the application encryption key can still require another sign-in. Existing sessions receive the longer cookie on their next visit if they have not already expired; expired sessions need one new sign-in. HTTPS-only production cookies, HttpOnly, SameSite protection and login throttling remain enabled.

To add the four Instagram links supplied when the project was created, run:

```sh
go run . db:seed instagram-sources
```

The command is optional and safe to rerun. It creates source-only drafts; organizers, prizes, rules and dates must be checked manually. Instagram post and reel links are normalized to remove sharing parameters and prevent duplicate records.

## Workflow

Use **Kotak tautan** to collect source links for later review. It accepts links in batches, skips duplicates already in the inbox or catalogue, and can prefill a draft's source link. Adding a link does not make it an active task.

1. Save a title and an original source link. Leave unverified fields blank and start in Draft.
2. Record the organizer, platform, prizes and value, winner count, entry instructions, eligibility and region, official rules, entry dates and time zone, results, and notes as available.
3. Add one category and up to 20 labels. Create or rename terms under **Categories & labels**. Search by title, source URL, organizer, summary, or prize, and combine filters for status, platform, category, and label.
4. Update the status as the giveaway progresses. **Archived** hides the record from the default catalogue without deleting it; use the Archived filter to find it. A past deadline is flagged on an Open detail page, but the app does not change its status automatically.

## Personal checklists

Sign-in opens **My tasks**. Every member gets **Open** giveaways that have started (or have no start date) and whose task cutoff is still in the future, subject to their account exclusions. Official deadlines always take priority. If the official deadline is blank, the temporary task cutoff is the earlier of **72 hours after the original creation timestamp** or **24 hours before a valid official announcement**. Edits and reloads never restart the clock. Temporary cutoffs are labelled in the catalogue, details and tasks; the official date fields remain blank, and they do not invent a winner-announcement schedule or prove the giveaway has ended. Drafts and Upcoming giveaways remain outside tasks. Expired tasks drop off automatically, retaining all completion history.

Migration `000015_activate_new_discovery` activates only missing-deadline drafts from the owner's verified import IDs 669–768. It does not change known-date drafts, older imports, closed/archived/deleted records, official dates, rules, labels, account settings or completion history. Older drafts require separate review; temporary cutoffs already in the past are not extended just to make a task visible.

Set **Jenis tugas** in the giveaway editor to filter by the most involved required step: basic social interactions, filling out a form, posting a Story, or making a video. Tasks are sorted by deadline even when all types are shown. Pending and completed tasks have independent pages; filters and total counts apply across all pages.

Task tabs also combine **Estimasi total hadiah** (≤ Rp1 million, > Rp1–10 million, > Rp10 million), **Total pemenang** (1, 2–5, 6–10, >10), and **Total follow yang diperlukan** (1, 2, 3–5, >5). Counts include pending and completed giveaways across all pages, counting each giveaway once. Switching a tab preserves the other filters and resets pagination; completion and Jyo management keep the selections.

The editor has optional numeric `estimated_prize_idr` (total across all winners, in whole rupiah) and `required_follow_count` (mandatory accounts across all platforms; zero means no follow requirement). Recorded numeric values override automatic estimates. Without them, a simple rupiah amount in the existing prize-value field is treated as the estimated total; an explicit per-winner amount is multiplied only when winner count is known. Partial bundles, foreign currency and ambiguous ranges remain unknown. Follow inference accepts only a single explicit Instagram follow clause with named handles, deduplicates handles and stops before tagging/comment/other actions. Optional, generic sponsor and multi-platform instructions need a manually recorded count. Unknown values remain in **Semua**, outside numeric ranges. No external post fetching or price lookup is performed.

Migration `000012_add_task_metrics` adds two nullable columns only. It does not backfill or rewrite legacy text, dates, labels, account settings, exclusions or completion history. Estimates are calculated at read time until explicitly recorded.

Use **Akun saya** to save multiple handles for Instagram, TikTok, Facebook, YouTube, or X. Only handles are stored; the app does not connect to or sign in to social platforms. Rename a handle to correct it or track a username change on the same account. Archive an unused account to hide it from tasks, or restore it to recover its checklist history.

Open the original source to enter manually. **Tugas saya** shows a separate completion button for each active account on the giveaway's platform, and moves the giveaway to **Selesai** only after all matching accounts are marked. Marking or undoing completion updates the lists and counts without reloading the page when JavaScript is enabled. Without a matching account, the original member-level button is available. Member-level history is retained separately and never automatically applied to a particular account. Each completion can be undone while the giveaway is open. Follow the organizer's rules on multiple entries. Checking off a task does not submit an entry.

In **Akun saya**, use **Kecualikan jenis tugas** to omit selected task types for an individual account. If all active accounts for a platform exclude a task type, those tasks are hidden for that member. Clearing an exclusion restores the account's saved progress.

## Pemeriksaan pemenang bersama

Menu **Cek pemenang** (`/hasil`) adalah antrean bersama untuk semua anggota, bukan tugas masuk giveaway baru. Program muncul sekali jika minimal satu penyelesaian tersimpan dari siapa pun (akun sosial maupun riwayat lama tanpa akun), program sudah berakhir, dan **jadwal cek pemenang sudah tiba**. Jadwal resmi **Pengumuman pemenang** diutamakan, menggunakan zona waktu program. Jika kosong, antrean memakai **24 jam setelah batas ikut serta**; perkiraan ini bukan tanggal pengumuman resmi dan tidak ditulis ke kolom pengumuman. Jika kedua tanggal kosong atau tanggal lama tidak valid, program tidak masuk antrean sampai diperbaiki lewat katalog. Program berstatus Dibuka atau Diarsipkan memerlukan tenggat yang sudah lewat; Draf, Segera dibuka, Dibatalkan, dan program dihapus tidak masuk. Riwayat akun yang diarsipkan atau dikecualikan tetap dihitung. Tidak perlu semua akun menyelesaikan program.

Daftar diurutkan menurut jadwal cek paling awal, memiliki pagination 24 program, dan tab dengan jumlah total lintas halaman. Aturan jadwal berlaku pada semua tab dan hitungannya. **Perlu dicek** mencakup Belum diperiksa dan Belum diumumkan yang sudah waktunya diperiksa. Kartu menampilkan jadwal cek dan membedakan fallback dari jadwal resmi. Setiap anggota dapat membuka unggahan asli, melihat peserta yang sudah selesai, dan menyimpan:

- Status pemeriksaan: Belum diperiksa, Belum diumumkan, Pemenang dicatat, atau Hasil tidak tersedia.
- Beberapa nama/akun pemenang beserta hadiah, satu per baris; hanya informasi publik, tanpa alamat/nomor telepon.
- Tautan bukti pengumuman resmi, wajib jika pemenang dicatat.
- Hasil tim: Belum diketahui, Ada anggota tim menang, atau Tim tidak menang (sudah diverifikasi). Hasil tim tidak ditebak otomatis dari daftar yang mungkin belum lengkap.
- Catatan pemeriksaan, pemeriksa terakhir, dan waktu pemeriksaan. Hasil tidak tersedia memerlukan alasan dan dapat dibuka kembali.
- Jadwal pengumuman pemenang, langsung dari formulir pemeriksaan atau editor program. Tanggal mendatang menunda kemunculan di antrean sampai waktunya tiba; mengosongkannya mengaktifkan fallback. Formulir lama yang belum memiliki kolom ini tidak menghapus jadwal yang tersimpan. Tanggal tidak boleh mendahului batas ikut serta.

Catatan hasil dan tautan lama tetap digunakan, tidak disalin atau dihapus oleh migrasi. Menyimpan pemeriksaan tidak mengubah status program, tenggat, akun, atau penyelesaian peserta. Pengeditan bukti/daftar pemenang lewat editor katalog membuka kembali pemeriksaan; perubahan biasa yang tidak menyentuh hasil mempertahankan pemeriksaan. Konflik penyimpanan antaranggota ditolak, bukan menimpa perubahan orang lain. Tidak ada pengambilan hasil otomatis dari Instagram.

Setiap kartu antrean langsung menampilkan nama anggota, platform, dan akun yang pernah selesai pada program tersebut. Akun yang belum selesai tidak disertakan; akun arsip tetap terlihat. Riwayat lama tanpa akun tertentu diberi label terpisah, bukan ditebak sebagai akun sosial. Data peserta diambil sekaligus untuk halaman yang sedang dibuka, tanpa kueri per kartu.

Hasil juga dapat dicatat dari rincian katalog untuk program yang sudah berakhir meskipun belum ada penyelesaian tim; program tersebut tidak dimasukkan ke antrean bersama.

Migrasi `000013_create_giveaway_results` hanya menambah tabel pemeriksaan. Migrasi `000014_add_announcement_schedule` menambah `announced_unix` nullable dan mengisinya hanya dari jadwal lama yang valid beserta zona waktunya. Tidak mengubah teks tanggal, hasil, revisi, label, akun, pengecualian, atau progres. Tanggal lama yang rusak tetap disimpan apa adanya tanpa ditebak. Jalankan migrasi biasa setelah backup sebelum mengaktifkan rilis; jangan gunakan seed/reset database.

## Operations

Local development binds to loopback. For a hosted workspace, use HTTPS, set `APP_ENV=production` and the real `APP_URL`, protect the application key and database, and set a unique shared password at least 8 bytes long (16 or more recommended; never `password`). The app provides one shared-password sign-in form. Anyone with that password can select any name, so the name is for tracking and is not independent proof of identity. Use individual authentication or an additional access layer if stronger identity controls are needed. Every signed-in member can edit catalogue details; only the Jyo session can change existing program categories/task groups, soft-delete, or restore programs. Put SQLite on a persistent volume and back it up with a consistent snapshot rather than copying only the database file while writers are active. Do not add private contact details to giveaway records. Production releases use the CI-gated, Giveaway-only OVH receiver described in [operations](ops/README.md). The persistent SQLite database is backed up and restore-checked offsite before migration. Release retention keeps current plus two verified successful rollbacks.

## Verify

```sh
go mod verify
go test -race ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -o bin/giveaway .
```

### Pengelolaan program oleh Jyo

Pembaruan tenggat sementara atas permintaan pemilik dicatat terpisah dalam `temporary_deadline_base_unix`. Migrasi16 hanya memperbarui Club94, Pakumis90, PANOVA75, TECNO66 dan Cathy/Vention11, dengan pasangan ID+sumber kanonis yang tepat, berstatus Dibuka, tanpa tanggal resmi, tidak dihapus. Dasar waktu tetap 1 Januari2027 15:17:59 UTC (saat permintaan), bukan waktu deploy. Tenggat tetap `min(dasar+72jam, pengumuman-24jam)`, dan tanggal resmi selalu diutamakan. Edit/restart tidak mereset pembaruan; tanggal penambahan, bukti, hasil, akun, pengecualian dan progres anggota tetap utuh. Peringatan tanggal sementara menampilkan waktu pembaruan. Ini jadwal kerja internal, bukan konfirmasi bahwa penyelenggara masih menerima entri.

Di kartu tugas, **Kelola program** memungkinkan sesi Jyo mengubah jenis tugas dan kategori hadiah tanpa mengubah aturan, label, tenggat, atau progres anggota. **Hapus program** meminta konfirmasi, lalu menyembunyikan program dari katalog dan tugas semua anggota tanpa menghapus data. Sesi Jyo dapat memulihkannya di `/giveaways/trash`; program kedaluwarsa tetap tidak muncul sebagai tugas aktif. Riwayat penyelesaian dan pengecualian akun tetap tersimpan.

Endpoint pengelolaan dan perubahan klasifikasi melalui editor dilindungi di server untuk sesi `jyo`. Kata sandi bersama tetap memungkinkan pemegangnya memilih nama Jyo; ini pembatasan berdasarkan sesi nama, bukan verifikasi identitas individual. Migrasi menambahkan `deleted_at` nullable dan tidak menghapus atau menyemai ulang data.
