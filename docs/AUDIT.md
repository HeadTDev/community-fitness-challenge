# Community Fitness Challenge – Kód- és projektaudit

**Dátum:** 2026-12-16
**Vizsgált állapot:** `main` @ `28cb959` (utolsó commit: 2026-04-16)
**Hatókör:** teljes repó: `backend/` (Go), `infra/`, `docker-compose.yml`, `Makefile`, CI, `tests/`, `.docs/` (devplan + build config)
**Párhuzamos nézet:** [`audit.html`](audit.html). Ugyanaz a tartalom, ugyanazokkal a finding-ID-kkal, kattintható és szűrhető formában.

---

## 0. Módszertan és korlátok

- **Két körben készült.** Az első kör statikus kódolvasás volt. A második körben (2026-12-16) Go toolchainnel, futó Dockerrel és a valódi `.env`-vel **futtatva is ellenőriztem**: build, vet, unit és integrációs tesztek, a projekt saját verifier-e, élő HTTP-próbák. Az eredmények a 0.1 pontban vannak. A futtatással igazolt megállapítások **„✅ reprodukálva”** jelölést kaptak. Ahol a viselkedés továbbra sem biztos, ott **„ellenőrizendő”** áll.
- A CI (`.github/workflows/ci.yml`) csak `go test ./... -v`-t futtat. A DB- és AWS-tesztek DB nélkül **csendben skip-elnek**, a CI-ben nincs `-race`, `vet` és lint. Egy zöld CI tehát keveset bizonyít.
- Súlyossági skála:
  - **Kritikus:** élesben azonnali biztonsági vagy adatintegritási probléma, illetve a projekt célját blokkolja.
  - **Magas:** valódi bug vagy komoly kockázat, a folytatás előtt javítandó.
  - **Közepes:** a minőséget, a karbantarthatóságot vagy a skálázást rontja.
  - **Alacsony:** higiénia, kényelem.
- A `.env` szándékosan nincs a repóban. A második körben a gyökér `.env` már megvolt. A kulcsai a kódhoz igazodnak (értéket nem írtam ki: a kulcsneveket néztem, illetve azt, hogy a portok az alapértéken állnak-e), az `APP_ENV` és az `S3_PUBLIC_URL` viszont hiányzik belőle (lásd OPS-02).

### 0.1 Futtatási eredmények (2026-12-16)

| Ellenőrzés | Eredmény |
|---|---|
| `go build ./...` (Go 1.27.5, a `go.mod` 1.26.1-et kér) | ✅ OK |
| `go vet ./...` | ✅ Tiszta |
| `gofmt -l` (a commitolt, LF-es tartalomra) | ⚠️ 7 fájl formázatlan (TEST-01) |
| Unit tesztek (`go test ./...`, DB nélkül) | ❌ 1 bukás: `TestLogService_SubmitDailyLog_TimezoneNormalized`, dátum miatt elavult teszt (TEST-04). **A CI a `main`-en emiatt piros lenne.** |
| `docker compose up` tiszta gépen | ❌ **Nem indul el** három okból (OPS-07). Csak egy repón kívüli, ideiglenes compose override-dal sikerült elindítani |
| Migrációk (000001–000009) | ✅ Mind lefutott |
| Projekt verifier (`--profile test`) | ⚠️ 85 ellenőrzésből 4 bukás. A seed után 1 bukás maradt: **„Leaderboard Fallback”**, ami a BUG-01 élő tünete |
| Go integrációs tesztek (az `api` konténerben, valódi PG + LocalStack) | ❌ `adapter/postgres` és `aws` bukik (elavult tesztek, egy tisztázatlan SQS-hiba, TEST-04). Az `integration` csomag ✅ |
| Élő HTTP-próbák (curl) | SEC-01, SEC-03, BUG-01, BUG-02, BUG-03 ✅ **reprodukálva** (részletek az adott pontoknál) |
| Postgres és Redis elérhetősége a hostról | Nem elérhető: az `internal` hálózat miatt a portpublikálás hatástalan. Ez a SEC-09-et pontosítja |
| HTML-nézet renderelése | ⚠️ Vizuálisan nem ellenőrizve: a Brave headless ezen a gépen beragadt. A beágyazott JS szintaxisa és a két dokumentum egyezése ellenőrizve (Függelék B) |

---

## 1. Vezetői összefoglaló

**Röviden:** a backend alapjai rendben vannak (rétegzés, paraméterezett SQL, tranzakció a join-nál, értelmes DB constraint-ek, graceful shutdown). Production-kész viszont még nincs. Van benne néhány **valódi logikai hiba** (az eltűnő leaderboard, az időzóna, a 0 értékű metrikák elutasítása), néhány **fail-open biztonsági alapértelmezés** (bárki admin tokent kérhet, alapértelmezett JWT secret), és az infrastruktúra **túl van méretezve** egy nulla felhasználós MVP-hez.

A legfontosabb pontok:

1. **A devplanben egyáltalán nincs Android** (0 említés). A 35–65. nap teljes egészében SwiftUI/SwiftData/HealthKit. Ha iOS-re **és** Androidra is ki akarod adni, a terv második felét újra kell írni. A mobil stack döntése ezért **az első lépés**, még az iOS-kódolás előtt.
2. **[SEC-01] Bárki admin tokent kérhet.** A `/auth/register-dev` admin jogú usert hoz létre, és csak akkor van letiltva, ha `APP_ENV=production`. Az `APP_ENV` alapértéke `development`, és a compose nem is állítja be.
3. **[BUG-01] Ha valaki kilép egy challenge-ből, eltűnik a leaderboard.** A kilépés törli a teljes Redis ZSET-et. A fallback-logika az üres ZSET-et „rendben lévőnek” tekinti, így üres, utána pedig egyszemélyes ranglista jelenik meg.
4. **[BUG-02] Nem lehet olyan naplót beküldeni, amelyben bármelyik metrika 0.** A `binding:"required"` int mezőn a 0-t hiányzó értéknek veszi. Ilyen napló pedig gyakori, például ha nincs aktív perc.
5. **[BUG-03] Az időzóna-kezelés hibás.** Minden UTC-ben fut, a `users.timezone` mező kihasználatlan. Egy budapesti user éjfél és 01:00/02:00 között vagy rossz napra naplóz, vagy „future date” hibát kap.
6. **[ARCH-01] Ugyanannak az adatnak 2–3 helyen van az „igazsága”** (participant_count, score, napi lock: DB, Redis, számolt érték). Outbox nélküli dual-write köti össze őket. A BUG-01, BUG-04 és BUG-05 is ebből ered.
7. **[OPS-01] Nincs út az élesítéshez.** Csak dev Dockerfile van (air hot reload), nincs prod build, IaC vagy deploy target. A devplan úgy zárul, hogy „AZ APP MŰKÖDIK LOCALBAN”. Store-ba viszont csak publikus HTTPS backenddel lehet kiadni.
8. **[OPS-02] Az env-kulcsok nem egyeznek.** A `.docs/Comm_Fitness_Challenge_Backend_Build_Config.txt` `.env` sablonja (`POSTGRES_*`, `DATABASE_URL`, `REDIS_URL`, `JWT_ACCESS_TOKEN_TTL`, `S3_BUCKET` …) **nem azokat a kulcsokat** használja, amiket a kód olvas (`DB_*`, `REDIS_HOST`…). Ha a másik gépről áthozott `.env` a sablont követi, az értékei **csendben figyelmen kívül maradnak**.
9. **[OPS-07] A dev stack tiszta gépen nem indul el** (futtatva igazolva). Valószínű ok (nem igazolt): a nem pinelt image-ek (`postgres:18-alpine`, `localstack-pro:latest`) azóta inkompatibilisen változtak. Windows-checkoutnál ráadásul a CRLF sorvégek eltörik a LocalStack init scriptet. Ezt kell elsőként rendbe tenni, mielőtt az új gépen folytatod.
10. **[TEST-04] A meglévő tesztek egy része piros, és ezt senki nem vette észre.** Egy unit teszt dátum miatt elavult, az integrációs tesztek március óta nem futnak le, mert a CI kihagyja őket.
11. **Stack:** a **Go backend maradjon**, a gondok nem a nyelvből jönnek. Érdemes viszont egyszerűsíteni: a Redis, az SQS, a LocalStack Pro és a külön WS service az MVP-ből kihagyható. Mobilra egy fejlesztővel, két platformra **cross-platform keretrendszert** javaslok (az indoklás a 8. fejezetben).
12. **MacBook:** natív SwiftUI-hoz (ez a jelenlegi terv) **kell**. Expo/React Native mellett az iOS build és a submit felhőben is megoldható, valódi iPhone-on tesztelve. A release előtti fázisra viszont egy olcsó Apple Silicon Mac erősen ajánlott (lásd 9. fejezet).

**Verdikt a devplanről:** az 1–34. nap (backend) gyorsan haladt. Kb. 4 naptári hét alatt készült el, 9 commit-napon, AI-asszisztenciával. A „Backend MVP kész” mérföldkő azonban félrevezető: a valódi auth, a WebSocket, a notifikáció, az anti-cheat, a challenge-életciklus és a deploy még hiányzik. A hátralévő 31 tervezett nap iOS-only scope mellett is optimista. Android, élesítés és store-folyamat mellett reálisan **60–100 „tervnap”** (becslés, lásd 7. fejezet).

---

## 2. Hol tart a projekt

### 2.1 Terv és valóság (képességek szerint)

| Terület | Terv szerint | Valós állapot |
|---|---|---|
| Dev környezet (Docker, PG, Redis, LocalStack, nginx) | DONE (1–4., 34.) | ⚠️ **Tiszta gépen nem indul** (OPS-07). Override-dal fut, dev-only, és LocalStack **Pro**-t igényel |
| Migrációk | DONE (5.) | ✅ Saját migrátor, 9 migráció. ⚠️ Lásd BUG-13 |
| User + profil + avatar | DONE (6., 12.) | ✅ CRUD, S3 upload. ⚠️ Lásd SEC-05 |
| Auth | DONE (9–10.) | ⚠️ **Csak dev-auth** (`register-dev`, admin role). Apple/Google login nincs. A refresh token nem visszavonható |
| Challenge CRUD, publish, join/leave, prize | DONE (14–19.) | ✅ Működik. ⚠️ BUG-04, SEC-08, BUG-11 |
| Daily log + scoring | DONE (22–27.) | ⚠️ BUG-02, BUG-03, BUG-05, BUG-06, BUG-07, BUG-09 |
| Leaderboard (Redis + PG fallback) | DONE (28–30.) | ❌ **BUG-01**: kilépés után hibás eredményt ad (élőben reprodukálva; a projekt saját verifier-e is ezen bukik) |
| Worker (SQS) | DONE (31–32.) | ⚠️ A `log_submitted` csak logol (no-op), csak a `send_email` működik |
| WebSocket | „placeholder” (34.) | ❌ Placeholder, 426-ot ad vissza |
| Notification, anti-cheat, GDPR delete | 54., 58., 63. | ❌ Nincs kész |
| Challenge-életciklus (upcoming → active → finished), díjkiosztás | **nincs a tervben** | ❌ Hiányzik |
| Production deploy | „jövőre” (65.) | ❌ Hiányzik |
| Push notification (APNs/FCM) | **nincs a tervben** | ❌ Hiányzik (az SNS topic létrejön, de semmi nem használja) |
| iOS app | 35–65. | ❌ Még el sem kezdődött |
| **Android app** | **nincs a tervben** | ❌ |

### 2.2 Méret és ütem

- Kb. 7 150 sor Go (tesztekkel; tesztek nélkül kb. 5 300), 9 migráció, 49 commit.
- Az első commit 2026-03-19-i, az utolsó 2026-04-16-i, **9 különböző commit-nap** alatt. Azóta kb. 8 hónapja nincs commit.
- A „nap” a tervben tehát **nem naptári nap**, és nem is egységnyi munka: az AI-asszisztált kódgenerálással egy commit-napba több „tervnap” fért bele. A hátralévő munka (mobil UI, store, valódi eszközös tesztelés) **nem gyorsítható ugyanígy**.

---

## 3. Erősségek

- **Tiszta rétegzés:** `domain/models`, `domain/repositories` (interfészek), `adapter/postgres|redis`, `handler/http`, `app` (DI). Könnyű benne eligazodni.
- **Paraméterezett SQL mindenhol**, SQL injection-gyanús string-összefűzés nincs.
- **Tranzakció és `SELECT … FOR UPDATE` a join kapacitás-ellenőrzésnél** (`challenge_service.go:173-243`). Ez a helyes minta.
- **Jó DB constraint-ek a `daily_logs`-on:** `UNIQUE(user_id, challenge_id, log_date)`, `CHECK`-ek a nem-negatív értékekre (`000009_create_daily_logs.up.sql`).
- **JWT:** van `token_use` megkülönböztetés (access és refresh), és ellenőrzi a HMAC algoritmust (`jwt.go:76`), így nem lehet `alg:none` vagy algoritmus-csere támadást csinálni.
- **HTTP szerver timeoutok és graceful shutdown** (`cmd/api/main.go:38-66`).
- **Strukturált logolás** (`slog`) request ID-vel. Egységes JSON válaszboríték (`pkg/response`).
- **Verziózott scoring** (`ScoringVersionV1`) determinisztikus teszt-fixture-rel. Ez később sokat ér.
- **A leaderboard rebuild staging kulcsra ír, majd atomikus `RENAME`-mel cseréli** (`cmd/leaderboard-rebuild/main.go:122-131`).
- **SQS DLQ** be van konfigurálva (`init-aws.sh`).
- **Service-réteg unit tesztek** és egy dokumentált devplan, napi elfogadási kritériumokkal.

> Megjegyzés: a kódban sok „Senior tip” komment áll fail-open alapértelmezések mellett (pl. `JWT_SECRET` default, `protected-mode no`). Ez nem kritika a szerző felé. Azt jelzi, hogy az AI-generált kódot **elfogadási tesztekkel kell ellenőrizni**, nem a kommentek alapján. A BUG-01 és a BUG-02 pont olyan hiba, amit egy-egy endpoint-szintű teszt azonnal elkapott volna.

---

## 4. Megállapítások

### 4.0 Összesítő

| ID | Súlyosság | Rövid leírás |
|---|---|---|
| SEC-01 | Kritikus | `register-dev` admin tokent ad, fail-open `APP_ENV` |
| SEC-02 | Kritikus | Alapértelmezett JWT secret, nincs fail-fast. A TTL-ek hardcode-oltak |
| BUG-01 | Kritikus | Leave után üres vagy egyszemélyes leaderboard |
| PLAN-01 | Kritikus | Az Android teljesen hiányzik a tervből |
| SEC-03 | Magas | Rate limit megkerülhető (`X-Verifier-ID`, `X-Forwarded-For`), CGNAT-problémák |
| SEC-04 | Magas | Refresh token nem forgatható és nem visszavonható |
| BUG-02 | Magas | 0 értékű metrikát tartalmazó napló elutasítva |
| BUG-03 | Magas | UTC napváltás, a user timezone kihasználatlan |
| BUG-04 | Magas | `participant_count` lost update a cover uploadnál |
| ARCH-01 | Magas | Több igazságforrás, outbox nélküli dual-write |
| OPS-01 | Magas | Nincs production build vagy deploy út |
| OPS-02 | Magas | Az env-kulcsok eltérnek (sablon vs. kód vs. compose) |
| OPS-03 | Magas | `sslmode=disable` és üres Redis-jelszó hardcode-olva, US régió |
| OPS-07 | Magas | A dev stack tiszta gépen nem indul (pineletlen image-ek, CRLF) |
| PLAN-02 | Magas | Hiányzó munkacsomagok (deploy, push, store, jog) |
| SEC-05 | Közepes | Upload: csak kiterjesztést ellenőriz, nincs méretlimit |
| SEC-06 | Közepes | HTML injection az e-mailben, PII az SQS-ben és a logban |
| SEC-07 | Közepes | Belső hibaüzenetek kiszivárognak (500) |
| SEC-08 | Közepes | Mások draft challenge-ei is listázódnak |
| BUG-05 | Közepes | A score szinkron nem atomikus, versenyhelyzet |
| BUG-06 | Közepes | Score csonkolás (INTEGER vs float) |
| BUG-07 | Közepes | A Redis lock 48 órára kizárhatja a usert |
| BUG-08 | Közepes | Nincs challenge-életciklus (status soha nem vált) |
| BUG-09 | Közepes | Visszamenőleges naplózás bármelyik múltbeli napra |
| BUG-11 | Közepes | Rossz hiba→HTTP státusz leképezés |
| ARCH-02 | Közepes | Szivárgó „clean architecture”, runtime type assertion-ök |
| ARCH-03 | Közepes | Duplikált authz, hiba-mapping, hardcode-olt konstansok |
| ARCH-04 | Közepes | Notification fan-out a request path-ban |
| ARCH-05 | Közepes | A domain modell HealthKit-specifikus, a scoring figyelmen kívül hagyja a Type/Goal mezőt |
| ARCH-07 | Közepes | Nincs API szerződés (OpenAPI) és lapozás, a leaderboard csak ID-ket ad |
| OPS-04 | Közepes | LocalStack Pro függőség, 8+ konténer |
| OPS-05 | Közepes | Nincs metrika, tracing vagy hibakövetés |
| TEST-01 | Közepes | A CI keveset bizonyít |
| TEST-02 | Közepes | Mock-nehéz tesztek, nincsenek handler/integrációs tesztek |
| TEST-04 | Közepes | Piros és elavult tesztek (dátum-bomba, márciusi integrációs tesztek) |
| PLAN-03 | Közepes | Irreális napbecslések a hátralévő részre |
| PLAN-04 | Közepes | A „Backend MVP kész” mérföldkő félrevezető |
| SEC-09 | Alacsony | Dev-higiénia (Redis, PG, nginx `/assets/`, docker.sock) |
| SEC-10 | Alacsony | A kliens által küldött Request-ID nincs validálva |
| BUG-10 | Alacsony | A streak a legutolsó naplótól számol, nem a mai naptól |
| BUG-12 | Alacsony | Séma és Go-modell eltérések, hiányzó `rows.Err()` |
| BUG-13 | Alacsony | Migrátor: minden nem-„up” érték rollbacket indít |
| BUG-14 | Alacsony | Versenyhelyzet a leaderboard rebuildben |
| BUG-15 | Alacsony | `users.email NOT NULL UNIQUE` ütközik a Sign in with Apple-lel |
| ARCH-06 | Alacsony | Halott kód és „üreges” DONE elemek |
| OPS-06 | Alacsony | Deprecated AWS endpoint resolver API |
| TEST-03 | Alacsony | 1223 soros bash E2E script |
| DOC-01 | Alacsony | A README hiányzó fájlra mutat, iOS-only leírás |
| DOC-02 | Alacsony | Repó-zaj (42 AI skill fájl), vegyes commit-stílus |

**Összesen: 49 megállapítás** (Kritikus: 4, Magas: 11, Közepes: 22, Alacsony: 12). Az OPS-07 és a TEST-04 a második, futtatásos körben került be.

---

### 4.1 Biztonság (SEC)

#### SEC-01 · Kritikus · Bárki admin tokent kérhet
- `app.go:116-118`: a `/auth/register-dev` route csak akkor nincs regisztrálva, ha `APP_ENV == "production"`.
- `config.go:51`: az `APP_ENV` alapértéke `"development"`. A `docker-compose.yml` `api` service-e **nem adja át** az `APP_ENV`-et.
- `auth_handler.go:44,52`: a létrehozott user **`RoleAdmin`**, és a végpont autentikáció nélkül hívható.
- **Hatás:** ha a szerver bármilyen nem-`production` értékkel (pl. `staging`, elgépelés, hiányzó env) publikusan elérhető, bárki korlátlan számú admin fiókot hozhat létre.
- **✅ Reprodukálva:** egy autentikáció nélküli `POST /auth/register-dev` olyan access tokent adott, amelynek a payloadjában `"role":"admin"` áll.
- **Javítás:**
  - Fail-closed legyen: a dev endpoint csak explicit `ENABLE_DEV_AUTH=true` flag mellett induljon, és a szerver **ne induljon el**, ha `APP_ENV` ismeretlen.
  - A dev user alapból `participant` legyen. Admin csak seedből vagy CLI-ból jöhessen létre.

#### SEC-02 · Kritikus · Gyenge alapértelmezett titkok, nincs fail-fast
- `config.go:72`: `JWT_SECRET` default `"super_secret"`. A compose default `fitchallenge_super_secret_key` (`docker-compose.yml`). Nincs minimális hosszellenőrzés, és hiányzó secretnél sem áll le az app.
- `app.go:52`: az access/refresh TTL **hardcode-olt** (15 perc / 7 nap). A sablonban szereplő `JWT_ACCESS_TOKEN_TTL` és `JWT_REFRESH_TOKEN_TTL` hatástalan.
- Nincs `iss`/`aud` claim. Ha a secret valaha máshol is előkerül, a tokenek átjárhatók.
- **Javítás:** a `LoadConfig` adjon vissza `error`-t. Productionben hiányzó vagy rövid (<32 byte) secret esetén a szerver álljon le. A TTL-ek jöjjenek configból. Kerüljön a tokenbe `iss` és `aud`.

#### SEC-03 · Magas · A rate limit megkerülhető, és mobilra rosszul méretezett
- `ratelimit.go:20-22`: ha a kliens `X-Verifier-ID` headert küld, az bekerül a kulcsba. **Minden kéréshez új érték küldésével a limit teljesen megkerülhető.**
- A Gin alapértelmezésben **minden proxyt megbízhatónak tekint** (`SetTrustedProxies` sehol nincs hívva). A `c.ClientIP()` így a kliens által küldött `X-Forwarded-For`-ból dolgozik, ami hamisítható. A 8080-as port ráadásul nginx nélkül, közvetlenül is publikált (`0.0.0.0:8080`).
- **✅ Reprodukálva:** 70 kérés a `/healthz`-re ugyanarról az IP-ről. A korlát kimerülése után egy tetszőleges `X-Verifier-ID` header, illetve egy hamis `X-Forwarded-For: 1.2.3.4` header **is** azonnal új, 60 kéréses keretet adott (60× 200, utána 429). Header-értékenként rotálva a limit tehát korlátlan.
- Mellékhatás: az elutasított kérés is bekerül a ZSET-be (`ratelimit.go:38`). Aki 429 után tovább próbálkozik, az a teljes ablakon át kizárva marad.
- Per-IP 60 kérés/perc (`ratelimit.go:66`): mobilhálózaton (CGNAT) sok user osztozik egy IP-n, ami fals 429-eket okoz. A limit a health probe-okra is vonatkozik.
- `app.go:85-86`: a rate limiter a `gin.Recovery()` **előtt** fut, így a limiterben keletkező pánikot nem kapja el semmi.
- **Javítás:**
  - Az `X-Verifier-ID` ágat törölni kell, a teszteket más módon kell kezelni.
  - `r.SetTrustedProxies([]string{"<nginx/LB CIDR>"})` kell, és a 8080-at nem szabad publikálni.
  - Az autentikált route-okon per-user limit legyen, az auth végpontokon szigorúbb per-IP limit.
  - A `Recovery` kerüljön az első helyre.

#### SEC-04 · Magas · A refresh token nem forgatható és nem visszavonható
- `auth_handler.go:82-128`: a refresh stateless JWT 7 napos élettartammal. Refreshkor nem forog (a régi továbbra is él), nincs `jti`, és nincs DB-ben tárolt session.
- **Hatás:** kijelentkezés, fióktiltás, ellopott token vagy jelszó/fiók-kompromittálódás esetén nincs mód a visszavonásra.
- **Javítás:**
  - A refresh token legyen opaque random string, hash-elve tárolva DB-ben (`sessions` tábla: user, device, expires, revoked_at).
  - Minden refresh forgassa a tokent, újrahasználat esetén pedig az egész token-család kerüljön visszavonásra.
  - A mobil kliens Keychain-ben (iOS), illetve Keystore-ban vagy EncryptedSharedPreferences-ben (Android) tárolja.

#### SEC-05 · Közepes · Feltöltések
- `challenge_handler.go:305-327` és `user_handler.go:138-164`: csak a fájl**kiterjesztést** ellenőrzi, a Content-Type is ebből jön. Nincs tartalom-alapú ellenőrzés (`http.DetectContentType` / magic bytes), és **nincs méretlimit** (`http.MaxBytesReader`).
- A cover upload időbélyeges kulcsot használ (`challenge_service.go:157`), így a régi képek árván maradnak. Az avatar kulcs `avatars/<userID>.jpg|.png`, így a jpg és a png változat egymás mellett is megmaradhat, és CDN-en elavult cache-t okoz.
- A kép a Go API-n keresztül streamel. Mobilnál a bevett minta a **presigned PUT URL**: a kliens közvetlenül S3-ba tölt, a szerver csak a végeredményt validálja.
- **Javítás:** legyen méretlimit (pl. 5 MB) és magic-byte ellenőrzés. Hosszabb távon presigned upload, átméretezés és a régi objektum törlése.

#### SEC-06 · Közepes · HTML injection az e-mailben, PII az üzenetsorban
- `challenge_service.go:485-486`: a creator által megadott `challenge.Title` **escape nélkül** kerül az e-mail HTML-be.
- `challenge_service.go:476-488`: a címzett e-mail címe az SQS payloadba kerül, a worker pedig logolja (`cmd/worker/main.go:131`). Hibás JSON esetén a teljes body-t is (`:104`).
- **Javítás:** `html/template` kell. Az üzenetben csak `user_id` utazzon, a címet a worker oldja fel. PII ne kerüljön a logba.

#### SEC-07 · Közepes · Belső hibák kiszivárgása
- `challenge_handler.go:143, 195, 234, 285, 444`: az 500-as válaszokban `err.Error()` megy ki, ami DB- és infrastruktúra-részleteket tartalmazhat.
- **Javítás:** központi hiba-leképezés (lásd ARCH-03). 5xx esetén generikus üzenet menjen ki, a részletek csak a logba.

#### SEC-08 · Közepes · Mások draftjai láthatók
- `challenge_repo.go:95-105`: a `List` semmilyen láthatósági szűrést nem végez. A `GET /v1/challenges` minden user számára visszaadja **mások draft challenge-eit** is. Ugyanez igaz a `GET /v1/challenges/:id`-re.
- Lapozás sincs: a lista korlátlan.
- **Javítás:** a nyilvános listában csak `status <> 'draft'` szerepeljen. A saját draftok külön endpointon (`/v1/me/challenges`) legyenek elérhetők. Kell kurzor-alapú lapozás is.

#### SEC-09 · Alacsony · Dev-higiénia (nem éles kockázat, de rossz minta)
- `infra/docker/redis/redis.conf`: `protected-mode no` és `bind 0.0.0.0`, jelszó nélkül.
- *Javítva a futtatás alapján:* a compose ugyan deklarálja az `5432` és `6379` portot, de mivel a `postgres` és a `redis` **csak** az `internal: true` `data-net`-en van, a Docker **nem publikálja** őket. A hostról mindkét port zárt volt, a DB tehát kívülről nem érhető el. A `ports:` bejegyzés így halott és félrevezető konfiguráció, és emiatt a Go integrációs tesztek sem futtathatók a hostról (lásd TEST-04).
- `nginx.dev.conf`: az `/assets/` a **teljes LocalStack gatewayt** proxyzza (beleértve a Secrets Manager API-t) a 80-as porton.
- A LocalStack megkapja a `/var/run/docker.sock`-ot, ami teljes host-hozzáférést jelent. Az image pedig `:latest`, nincs pinelve.

#### SEC-10 · Alacsony · Request-ID validálatlan
- `middleware/context.go:17`: a kliens által küldött `X-Request-ID` hossz- és formátum-ellenőrzés nélkül kerül a logba és a válaszba.
- **Javítás:** csak UUID formátumot kellene elfogadni, minden mást újragenerálni.

---

### 4.2 Logikai hibák és adatintegritás (BUG)

#### BUG-01 · Kritikus · Leave után eltűnik a leaderboard
- `challenge_service.go:287-290`: a `LeaveChallenge` **a teljes `leaderboard:<id>` ZSET-et törli**, nem csak a kilépő usert (`ZREM`).
- `leaderboard_service.go:217-218`: a `shouldUseFallbackForTop` `total <= 0` esetén `false`-t ad. Az üres Redis tehát „érvényes” válasznak számít, a PG fallback nem fut le, és **üres ranglista** jelenik meg.
- A következő naplóbeküldés `ZADD`-olja a beküldőt, így a ZSET-ben 1 elem lesz. Ekkor `total=1`, `len(top)=1`, a fallback továbbra sem fut, és **egyszemélyes ranglista** látszik.
- További tényezők:
  - A join **nem teszi be** a usert a ZSET-be 0 ponttal. A Redis így csak a naplózókat tartalmazza, a PG viszont minden résztvevőt. A rank hol Redisből, hol PG-ből jön, más-más populáción számolva.
  - A holtversenyek feloldása eltér: a Redis lexikografikusan **csökkenő** member szerint rendez, a PG `user_id ASC` szerint.
  - A rebuild drift-ellenőrzése Redist Redishez hasonlítja, ezért ezt nem veszi észre.
- **✅ Reprodukálva:** 3 user csatlakozik és naplóz, a leaderboard `top=3, total=3`. Egy user kilép, utána `top=0, total=0`, miközben a lekérdező saját rankja 2. A következő naplóbeküldés után `top=1, total=1`, holott 2 résztvevő maradt. A projekt saját verifier-e a hiba fallback-felén bukik („Leaderboard Fallback”: maga törli a Redis kulcsot). Az „E2E Flow: leave updates leaderboard” ellenőrzés viszont PASS, mert csak a HTTP 200-at, a törölt participation sort és a `success:true`-t nézi, a ranglista tartalmát nem (`tests/verify_infra.sh:1103-1107`).
- **Gyökérok:** ARCH-01 (dual-write két igazságforrással).
- **Javítás:** a legegyszerűbb, ha MVP-ben **elhagyod a Redis leaderboardot**. A PG ezt indexszel bőven elbírja (lásd 8.1). Ha Redis marad: join-nál `ZADD 0`, leave-nél `ZREM`, a fallback döntését pedig a PG-beli `COUNT`-tal kell összevetni, nem a Redis `ZCARD`-dal.

#### BUG-02 · Magas · 0 értékű metrikát tartalmazó napló elutasítva
- `challenge_handler.go:61-63`: `Steps`, `Calories`, `ActiveMinutes`: `binding:"required,min=0"`. A go-playground/validator a `required` szabálynál nem-pointer int esetén **a 0-t hiányzó értéknek tekinti**. Ezért pl. `{"steps": 8000, "calories": 300, "active_minutes": 0}` → **400**.
- Ez ellentmond a service logikájának („legalább egy metrika > 0”), és a valóságban gyakori eset.
- **✅ Reprodukálva:** `{"steps":5000,"calories":300,"active_minutes":0}` → `400 INVALID_INPUT`, „Field validation for 'ActiveMinutes' failed on the 'required' tag”.
- **Javítás:** a `required` kerüljön le (maradjon `min=0`), vagy legyen `*int` + `required`. Kell hozzá **handler-szintű teszt** is.
- Kapcsolódó API-ergonómia: a `log_date` `time.Time`, ezért teljes RFC3339 formátumot vár. A `"2026-12-16"` formájú dátum JSON parse hibát ad. Mobil kliensnek egyértelműbb egy `YYYY-MM-DD` string.

#### BUG-03 · Magas · Időzóna: UTC napváltás
- `log_service.go:101-106`: a „ma” `time.Now().UTC()`, a beküldött `log_date` is UTC-re normalizálódik. A `users.timezone` mezőt **semmi nem használja**.
- Példa: budapesti user, január 2., 00:30 helyi idő = január 1., 23:30 UTC.
  - `log_date` nélkül → a napló január 1-re kerül (rossz nap). Ha január 1-re már van napló, **409** jön.
  - `log_date=2026-01-02T00:00:00+01:00` esetén → UTC-re konvertálva január 1. Megint rossz nap.
  - `log_date=2026-01-02T00:00:00Z` esetén → „future date” hiba.
- Ugyanez érinti a challenge `start_date`/`end_date` határait is.
- **Javítás:** a kliens küldjön **helyi naptári dátumot** (`YYYY-MM-DD`) és IANA timezone-t. A szerver a user timezone-jában számolja a „ma”-t, és fogadjon el ±1 napos toleranciát. Ez tervezési döntés, a mobil kliens megkezdése előtt rögzíteni kell.
- **✅ Reprodukálva:** `log_date: "2026-12-16T00:30:00+01:00"` (budapesti helyi idő szerint 12-16) → a napló `2026-12-15` dátummal tárolódott.

#### BUG-04 · Magas · `participant_count` lost update
- `challenge_repo.go:57-66`: az `Update` **minden oszlopot** felülír, a `participant_count`-ot is.
- `challenge_service.go:143-171` (`UploadCoverImage`): `GetByID` zár nélkül fut, utána **S3 feltöltés** (ez másodpercekig tarthat), majd `Update`. Ha közben valaki joinolt vagy kilépett, a régi count visszaíródik.
- (A `PublishChallenge` ugyanezt a mintát követi. Ott a draft státusz miatt jelenleg nem lehet join közben, de a minta törékeny.)
- **Javítás:** célzott `UPDATE challenges SET image_url=$2, updated_at=now() WHERE id=$1`. A `participant_count`-ot csak a join/leave tranzakció írja, vagy legyen teljesen származtatott (`COUNT(*)`).

#### BUG-05 · Közepes · A score szinkron nem atomikus
- `log_service.go:155-169`: a napló insert, a `participations.current_score` frissítése és a Redis `ZADD` három külön lépés, **tranzakció nélkül**. Ha a 2. vagy 3. lépés hibázik, az csak `Warn` logot eredményez, és a pontszám elcsúszik.
- `log_service.go:320-328`: a `syncParticipationScore` read-all-then-write. Két, különböző napra szóló párhuzamos beküldés esetén a későbbi írás a korábbi (régebbi) összeget írhatja vissza.
- **Javítás:** egy tranzakcióban: `INSERT daily_log` és `UPDATE participations SET current_score = current_score + $score`, vagy `= (SELECT SUM(score) …)` ugyanabban a tx-ben.

#### BUG-06 · Közepes · Score csonkolás
- `participations.current_score INTEGER` (`000005`), míg a `daily_logs.score NUMERIC(7,2)`. A `log_service.go:327` `int(...)` konverzióval csonkol.
- **Hatás:** a leaderboardon `412`, a my-progress nézetben `412.87` látszik ugyanarra a userre. A csonkolás miatt több holtverseny is keletkezik.
- **Javítás:** `NUMERIC(10,2)` vagy fixpontos integer (pl. score×100) **mindenhol egységesen**.

#### BUG-07 · Közepes · A Redis lock kizárhatja a usert
- `log_service.go:126-133`: a `SETNX daily_log_lock:… 48h` **a DB insert előtt** fut. Ha a folyamat a kettő között áll le (deploy, crash, timeout), a lock megmarad, és a user **48 órán át** nem naplózhat arra a napra.
- A napi egyszeri naplózást **már garantálja** a DB `UNIQUE(user_id, challenge_id, log_date)`, és a repo a `23505`-öt `ErrAlreadyExists`-re fordítja. A Redis lock tehát nem véd semmi ellen, csak kockázatot hoz be, és a Redis kiesése esetén a naplózás teljesen leáll.
- **Javítás:** a lockot törölni kell, és a DB constraintre kell támaszkodni.

#### BUG-08 · Közepes · Nincs challenge-életciklus
- Az `active` és `finished` státuszt csak a seed állítja be. Nincs ütemezett job, ami `upcoming → active → finished` váltást végezne.
- **Következmények:**
  - A `JoinChallenge` csak a státuszt nézi, a dátumot nem, ezért **le nem zárt challenge-be a végtelenségig lehet joinolni**.
  - A díjak (`prizes.rank_required`) kiosztása, a végeredmény befagyasztása és a győztes értesítése sehol nincs megírva, és a tervben sem szerepel.
- **Javítás:** a státuszt származtasd a dátumokból (`now()` vs. `start/end`), vagy kell egy ütemezett job. A lezárás egy explicit „finalize” lépés legyen (eredmény-snapshot, díjak, értesítés).

#### BUG-09 · Közepes · Visszamenőleges naplózás
- `log_service.go:102-110`: a `log_date` **a challenge időablakán belül bármelyik múltbeli nap** lehet. Egy user a challenge utolsó napján az összes korábbi napot utólag kitöltheti.
- Mivel a metrikák kliensoldaliak (lásd ARCH-05), ez a legolcsóbb csalási út.
- **Javítás:** csak „ma” és „tegnap” (helyi idő szerint) legyen naplózható. A korábbi napok csak health-szinkronnal és a forrásadatok ellenőrzése után.

#### BUG-10 · Alacsony · A streak a legutolsó naplótól számol
- `log_service.go:300-318`: a streak a **legutolsó naplótól** számolja a folytonos napokat, nem a mai naptól. Ha valaki egy hete nem naplózott, a korábbi 10 napos szériája továbbra is „aktívnak” látszik.

#### BUG-11 · Közepes · Rossz hiba → HTTP státusz leképezés
- `challenge_service.go:129` („only draft challenges can be published”) és `:191` („cannot join … draft or finished”) sima `fmt.Errorf`, ezért a handler **500**-at ad. A helyes válasz 409 vagy 422 lenne.
- A „challenge full” válasz `410 Gone` (`challenge_handler.go:415`). A 409 szemantikailag pontosabb.
- **Javítás:** tipizált domain hibák kellenek (`ErrInvalidState`, `ErrForbidden` …) és **egy** központi `mapError` függvény.

#### BUG-12 · Alacsony · Séma és Go-modell eltérések *(ellenőrizendő)*
- `000006`: a `creator_id` nullable és `ON DELETE SET NULL`, a Go modellben viszont nem-pointer `uuid.UUID` (`models/challenge.go:29`). Ha egy creator user törlődik, a challenge beolvasása scan-hibát adhat.
- Hasonló eset: a `participant_count`, `max_participants`, `goal` (`DEFAULT 0`, de `NULL` megengedett), valamint a `users.role` és `users.timezone` nullable oszlopok nem-pointer Go típusra scannelődnek.
- A `challenges.status` és `type` mezőn nincs `CHECK` constraint, és `end_date > start_date` ellenőrzés sincs DB-szinten.
- A `rows.Err()` csak a `prize_repo`-ban van ellenőrizve. A többi `List…` függvény egy menet közbeni hibánál csendben csonka listát ad vissza.
- Az `idx_participations_score` globális index a `current_score`-on. A leaderboard lekérdezéshez `(challenge_id, current_score DESC, user_id)` index kellene.
- Az `idx_users_apple_id` és `idx_users_email` redundáns, mert a `UNIQUE` már indexet hoz létre.

#### BUG-13 · Alacsony · Migrátor
- `cmd/migrate/main.go:48-52`: `if *direction == "up" … else runDown`. Bármilyen elgépelés (`-dir upp`) **rollbacket** indít.
- A `getVersion` figyelmen kívül hagyja a parse-hibát. Nincs advisory lock (két párhuzamos migrate versenyezhet). A futás az aktuális könyvtárhoz kötött (`migrations/*.sql`).
- **Javítás:** érett eszköz, pl. `goose` vagy `golang-migrate` (embed FS, lock, verziókezelés). A saját migrátor kiváltása kevesebb kód és kevesebb kockázat.

#### BUG-14 · Alacsony · Versenyhelyzet a leaderboard rebuildben
- `cmd/leaderboard-rebuild/main.go`: a PG olvasása és a `RENAME` között beérkező score-frissítések elvesznek. A teljes adathalmaz memóriába kerül.
- MVP-ben irreleváns, de ha a Redis kiesik (lásd 8.1), ez a probléma is megszűnik.

#### BUG-15 · Alacsony · `users.email NOT NULL UNIQUE`
- A Sign in with Apple az e-mail címet **csak az első bejelentkezéskor** adja át, gyakran privát relay címként. Androidon Google loginnal más cím is jöhet ugyanahhoz a személyhez.
- A soft-delete (`deleted_at`) miatt a törölt user e-mail címe foglalt marad, így újraregisztrálni nem lehet.
- **Javítás:** külön `auth_identities` tábla (provider, subject). Az e-mail legyen nullable. Unique index legyen `WHERE deleted_at IS NULL` feltétellel.

---

### 4.3 Architektúra (ARCH)

#### ARCH-01 · Magas · Több igazságforrás, outbox nélküli dual-write

| Adat | Hol él | Mi írja |
|---|---|---|
| Résztvevőszám | `challenges.participant_count`, Redis `challenge_count:<id>`, `COUNT(*) participations` | join/leave tx, cache sync, rebuild |
| Pontszám | `SUM(daily_logs.score)` (float), `participations.current_score` (int), Redis ZSET | log service 3 külön lépésben |
| Napi egyszeri naplózás | Redis `SETNX`, DB `UNIQUE` | log service |
| Esemény (log_submitted, email) | DB commit **után** SQS `SendMessage`, best-effort | log/challenge service |

- Minden ilyen pár egy-egy versenyhelyzet- vagy drift-forrás (BUG-01, BUG-04, BUG-05, BUG-06, BUG-07).
- Ha az SQS nem elérhető, az esemény **elvész**: csak `Warn` log keletkezik, nincs retry és nincs outbox.
- **Profi minta:**
  - Egy igazságforrás legyen (Postgres). A többi vagy származtatott, vagy cache, explicit invalidálással.
  - Az eseményeket ugyanabban a tranzakcióban kell sorba tenni (transactional outbox, vagy Postgres-alapú job queue, pl. River, ahol a job insert része a tx-nek).

#### ARCH-02 · Közepes · Szivárgó „clean architecture”
- A `domain/db.go` közvetlenül importálja a `pgx`-et és a `go-redis`-t. A `domain/services` importálja az `internal/aws`-t. A domain tehát infrastruktúra-függő.
- **Runtime type assertion** pótolja a típusbiztos DI-t:
  - `s.redisClient.(redisSetNXClient)` (`log_service.go:121`), `.(redisLeaderboardWriter)` (`:331`)
  - `s.challengeRepo.(repositories.ChallengeRepositoryWithTx)` (`challenge_service.go:182-183`). Ha egy mock vagy új implementáció nem teljesíti, **pánik** lesz.
  - `WithTx(tx any)` + `tx.(domain.DB)`: típusbiztonság nélkül.
- **Profi minta:**
  - Kis, a használat helyén definiált interfészek (pl. a log service csak azt kérje, amit használ).
  - Tranzakciókezelés egy `TxRunner`/unit-of-work függvénnyel: `InTx(ctx, func(r Repos) error)`.
  - Vagy `sqlc`, ahol a `Queries.WithTx(tx)` típusbiztos.

#### ARCH-03 · Közepes · Duplikáció és hardcode-olt konstansok
- A „creator vagy admin?” ellenőrzés 5× ismétlődik (`challenge_service.go:121, 150, 349, 376, 413`).
- A handlerekben a hiba-leképezés kb. 15× van copy-paste-elve, és mindenhol kicsit eltér (BUG-11, SEC-07). A `getUserID` két handlerben is külön implementálva van.
- Hardcode-olt nevek több helyen, config nélkül:
  - queue: `"fitchallenge-jobs"` (`cmd/worker/main.go:18`, `challenge_service.go:51`, `log_service.go:18`)
  - bucket: `"fitchallenge-assets"` (`challenge_service.go:49`, `models/user.go:33`)
  - sender: `"noreply@fitchallenge.local"` (`cmd/worker/main.go:19`, `challenge_service.go:52`)
- A `GetQueueURL` **minden egyes küldés előtt** lefut (`log_service.go:253`, `challenge_service.go:446`), ami minden napló-beküldésnél egy extra hálózati kör.
- **Javítás:** `authorizeChallengeOwner()` helper, egyetlen `mapError(c, err)`, a konstansok a configba, a queue URL feloldása indításkor.

#### ARCH-04 · Közepes · Notification fan-out a request path-ban
- `challenge_service.go:441-501`: a publish HTTP kérésen belül fut le a résztvevők listázása, majd **résztvevőnként** egy user lekérdezés (N+1) és egy SQS küldés. Ennyi a 30 s-os `WriteTimeout`-on belül.
- **Javítás:** a request egyetlen „challenge_published” jobot tegyen a sorba. A fan-out a worker dolga legyen, idempotencia kulccsal. Ma a worker az `idempotency_key` mezőt figyelmen kívül hagyja.

#### ARCH-05 · Közepes · A domain modell HealthKit-specifikus, a scoring nem méltányos
- `models/daily_log.go`: `HealthKitDataHash` és `SourceBundleIDs` mezők. Androidon a Health Connect más forrásazonosítókat (package name) és más adatmodellt használ. Platformsemleges `source` modell kell (`platform`, `source_app`, `was_user_entered`, `sample_count` …).
- **A hash nem anti-cheat:** a kliens számolja, tehát a kliens azt küld, amit akar. A szerver csak plauzibilitást ellenőrizhet. A valódi jel a forrás: manuális bevitel (`wasUserEntered` / `HKMetadataKeyWasUserEntered`) vagy eszközről származó adat.
- **Platformok közti méltányosság:** az Apple „active energy” és a Health Connect „total calories burned” nem ugyanaz. Ha a scoring kalóriát használ, az androidos és az iOS-es userek nem összemérhetők. Csak aktív energiát érdemes használni, és dokumentálni kell. *(Ellenőrizendő, melyik Health Connect rekordtípus felel meg pontosan.)*
- A scoring (`scoring_service.go`) **figyelmen kívül hagyja** a `challenge.Type` és `challenge.Goal` mezőt. Minden challenge fix célértékkel számol (15 000 lépés / 1 000 kcal / 60 perc), napi 100 pontos plafonnal. **Aki eléri a célt, mindenki holtversenyben van a csúcson.** Ez termékszintű döntés, de most implicit.
- A challenge `type` mezője validálatlan (`binding:"required"`, `oneof` nélkül), és DB `CHECK` sincs rajta.

#### ARCH-06 · Alacsony · Halott kód és „üreges” DONE elemek
- `aws.NewSecretsClient`: sehol nincs használva. A Secrets Manager integráció valójában nem működik.
- `pkg/validator`: nincs használva (a Gin saját validátort használ).
- `challengeService.syncParticipantCount`, `DailyLogRepo.GetByUserChallengeDate`, `S3Client.ListFiles` és `DeleteFile`: nincs hívójuk.
- `GET /v1/aws-status` (`health_handler.go:58-65`): **statikusan** `"ok"`-t ad vissza, nem ellenőriz semmit.
- `cmd/ws`: placeholder. A worker `log_submitted` ága csak logol.
- Ezek a devplanben DONE-ként szerepelnek. Érdemes vagy törölni őket, vagy a tervben „scaffold” státuszra állítani, hogy a státusz valós legyen.

#### ARCH-07 · Közepes · API szerződés
- Nincs OpenAPI vagy más géppel olvasható szerződés, csak Postman collection. Két mobil platformnál (és cross-platform kliensnél) a **generált kliens** sok hibát megelőz.
- A leaderboard csak `user_id`-t ad vissza, nevet és avatart nem. A kliensnek így N további kérést kellene indítania, és a privacy (becenév vs. valódi név) sincs eldöntve.
- Nincs lapozás: a `ListChallenges` korlátlan, a leaderboard `limit` hardcode-oltan 20 (`challenge_handler.go:568`). A devplan 47. napja viszont infinite scrollt vár.
- **Javítás:** OpenAPI spec (spec-first `oapi-codegen`-nel, vagy code-first, pl. `huma`). Belőle generált mobil kliens, kurzor-alapú lapozás és beágyazott `display_name`/`avatar_url` a ranglista-elemekben.

---

### 4.4 Üzemeltetés és infrastruktúra (OPS)

#### OPS-01 · Magas · Nincs production út
- Csak `backend/Dockerfile.dev` van (air hot reload, `go install …@latest` build közben). Nincs multi-stage prod image, `docker-compose.prod.yml`, IaC, deploy target és TLS konfiguráció.
- A devplan 65. napja szerint „MVP KÉSZ! AZ APP MŰKÖDIK LOCALBAN”, és a deployment guide „jövőre” van ütemezve. **TestFlight vagy Play internal testing csak publikus HTTPS backenddel működik**, ezért az élesítést előre kell hozni (lásd 11. fejezet).

#### OPS-02 · Magas · Az env-kulcsok eltérnek
- Három forrás, három eltérő kulcskészlet. A másik gépről áthozott `.env` esetén ez csendes hibát okozhat.

| Build Config sablon (`.docs/…Build_Config.txt`) | A kód ezt olvassa (`config.go`) | Megjegyzés |
|---|---|---|
| `POSTGRES_HOST/PORT/DB/USER/PASSWORD` | `DB_HOST/PORT/NAME/USER/PASSWORD` | **Más kulcsnév**: a sablon értékei hatástalanok |
| `DATABASE_URL` | – | Nincs használva |
| `REDIS_URL` | `REDIS_HOST`, `REDIS_PORT` | Más formátum |
| `JWT_ACCESS_TOKEN_TTL`, `JWT_REFRESH_TOKEN_TTL` | – (hardcode, `app.go:52`) | Hatástalan |
| `AWS_REGION` | `AWS_DEFAULT_REGION` | Más kulcsnév |
| `S3_BUCKET`, `SQS_QUEUE_NAME`, `SES_SENDER_EMAIL` | – (hardcode) | Hatástalan |
| `APP_ENV` | `APP_ENV` | ✅ Egyezik, **de a compose nem adja át** az `api`-nak (SEC-01) |
| – | `S3_PUBLIC_URL` | A compose nem adja át, ezért a default `http://localhost:4566` marad, és **valódi telefonon a képek nem töltődnek be** |
| – | `API_READ_TIMEOUT`, `DB_MAX_CONNS`, … | Csak a kódban léteznek |

- A repóban lévő `.env.example` már a `DB_*` kulcsokat használja, és megfelel a kódnak. **Az áthozott `.env`-et ehhez kell igazítani, nem a Build Config sablonhoz.**
- *Futtatás után:* az áthozott gyökér `.env` kulcsai (`DB_*`, `REDIS_HOST/PORT`, `AWS_*`, `JWT_SECRET`, `LOCALSTACK_AUTH_TOKEN`, `PERSISTENCE`, `API_PORT`) **megfelelnek a kódnak**, `backend/.env` pedig nincs. Hiányzik viszont az `APP_ENV` és az `S3_PUBLIC_URL`, amit a compose amúgy sem adna át.
- Rejtett csapda: a `DB_PORT`, a `REDIS_PORT` és az `API_PORT` egyszerre jelenti a **host publish portot** és a konténeren belüli **csatlakozási portot** (`docker-compose.yml:16/79`, `:34/81`, `:74/86`). Az nginx és a verifier ráadásul a 8080-at fixen tartalmazza. Mivel a DB és a Redis publikálása amúgy is halott (SEC-09), gyakorlati ütközés csak az `API_PORT`-nál várható; ha azt átírod, az nginx és a verifier továbbra is a 8080-at keresi. A `DB_PORT` vagy a `REDIS_PORT` átírása pedig a belső kapcsolatot töri el. Jelenleg mindhárom a default értéken áll.
- Árnyalat: a compose a **gyökér** `.env`-ből interpolál (`${DB_USER}`), a Go app viszont a `godotenv.Load()` miatt a konténer cwd-jéből, vagyis a **`backend/.env`**-ből olvas, ha az létezik (`./backend:/app` mount). Két `.env` két különböző hatással: érdemes egyre szűkíteni.
- **Javítás:** egy kanonikus kulcslista (a `.env.example` legyen az igazság), indításkori config-validáció, és a Build Config sablon frissítése vagy archiválása.

#### OPS-03 · Magas · TLS és credential-kezelés hardcode-olva
- `adapter/postgres/connection.go:14`: `sslmode=disable` fixen, és a jelszó nincs URL-escape-elve (speciális karakter esetén a DSN eltörik). Managed Postgreshez (RDS, Neon …) TLS kell.
- `adapter/redis/connection.go:17`: `Password: ""` fixen, és TLS sincs. Managed Redishez kódmódosítás kell.
- A devplan állítása, hogy élesítéskor „CSAK az `AWS_ENDPOINT_URL` env var-t kell eltávolítanod”, **nem igaz**: a DB, a Redis és a secretek kezelése is változtatást igényel.
- A régió `us-east-1` (`config.go:75`). **Egészségügyi adat és EU-s userek esetén EU régió kell** (pl. `eu-central-1`), lásd 10. fejezet.

#### OPS-04 · Közepes · LocalStack Pro függőség és nehéz dev környezet
- A `localstack/localstack-pro:latest` **auth tokent** igényel (student plan). Ha lejár vagy megváltozik, a teljes dev környezet leáll. A konténer docker.sock-ot kap, és nincs verzióra pinelve.
- *Futtatva:* a 2026.12-es **community** `localstack/localstack:latest` image is auth tokent kér, és nélküle `exit 55`-tel kilép. A „váltsunk az ingyenes LocalStackre” tehát már nem kiút. A tokennel a Pro licenc aktiválódott, és S3/SQS/SES működött.
- 8 compose service (postgres, redis, localstack, api, worker, websocket, nginx, migrate), plusz a verifier. Egy egyfős MVP-hez ez sok mozgó alkatrész.
- A ténylegesen használt AWS szolgáltatás: S3, SQS és SES (Secrets nem, SNS nem). Ezek kiválthatók, lásd 8.1.

#### OPS-05 · Közepes · Megfigyelhetőség
- Csak logok vannak: nincs metrika (Prometheus/OTel), tracing és hibakövetés (pl. Sentry).
- Vegyes logolás: `log.Printf` emojikkal és `slog` JSON-nal keverve.
- A worker üres sornál **10 másodpercenként** heartbeat logot ír (`cmd/worker/main.go:77`), ami élesben zaj és költség.
- **Mobil kliensnél** crash reporting is kell (Sentry, Firebase Crashlytics).

#### OPS-06 · Alacsony · Deprecated AWS endpoint API
- `aws/client.go:31`: az `EndpointResolverWithOptions` az AWS SDK Go v2-ben deprecated. Helyette a service-enkénti `BaseEndpoint` opció javasolt. *(Ellenőrizendő a használt SDK-verzió release note-jaiban.)*

#### OPS-07 · Magas · A dev stack tiszta gépen nem indul el *(✅ futtatva igazolva)*
A `docker compose up` egy friss gépen, üres volume-okkal három egymástól független okból áll meg:
1. **Postgres restart-loop.** A `postgres:18-alpine` (18.7) image `PGDATA`-ja `/var/lib/postgresql/18/docker`. Ha `/var/lib/postgresql/data` mount létezik (`docker-compose.yml:11`), az entrypoint még üres volume esetén is hibával kilép („in 18+, these Docker images are configured to store database data in a format …”). Emiatt semmi más nem indul el.
2. **A LocalStack soha nem lesz healthy.** A `localstack-pro:latest` image-ben már nincs `curl`, a healthcheck (`:62`) pedig `curl`-t hív. Az `api`, a `worker`, az `nginx` és a `migrate` mind erre vár (`depends_on: service_healthy`).
3. **CRLF-checkout.** Nincs `.gitattributes`, a gépen `core.autocrlf=true`, ezért a `infra/localstack/init-aws.sh` `#!/bin/bash\r` shebanggel kerül a konténerbe. A LocalStack „No such file or directory” hibát ad, és nem jön létre se bucket, se queue. (A `verify_infra.sh`-t a compose `dos2unix`-szal kezeli, tehát a probléma ismert volt, csak nem gyökerénél lett megoldva.)
- **Közös gyökérok:** nem pinelt image-tagek (`:latest`, lebegő `18-alpine`) és platformfüggő sorvégek. *Valószínű, de nem igazolt*, hogy a másik gépen régebbi, cache-elt image-ekkel működött: a `postgres:18-alpine` az 1. nap óta, a `curl`-ös healthcheck 2026-03-23 óta van a compose-ban.
- **Javítás:**
  - Pinelt image-verziók (konkrét tag vagy digest), frissítés csak tudatosan.
  - Postgres 18-nál `/var/lib/postgresql` mount. **Meglévő adat esetén** (a másik gépen) inkább explicit `PGDATA=/var/lib/postgresql/data`, hogy ne vesszen el semmi.
  - `curl` nélküli healthcheck (pl. python one-liner vagy a LocalStack saját CLI-je).
  - `.gitattributes`: `*.sh text eol=lf`, `*.go text eol=lf`. Ez a Windows alatti `gofmt`-zajt is megszünteti.
- Az audit futtatásához ezt egy **repón kívüli**, ideiglenes compose override-dal kerültem meg (`PGDATA`, python healthcheck, LF-es init script másolat). A repó fájljai változatlanok.

---

### 4.5 Tesztelés (TEST)

#### TEST-01 · Közepes · A CI keveset bizonyít
- `ci.yml`: csak `go test ./... -v` fut. A DB- és AWS-tesztek `t.Skip`-pel kimaradnak, mert a CI-ben nincs se Postgres, se LocalStack. Nincs `-race`, `go vet`, `golangci-lint`, migráció-ellenőrzés és build-ellenőrzés a többi binárisra.
- A workflow minden branch minden pusholásakor fut (`on: push` szűrés nélkül).
- *Futtatva:* a `go vet` tiszta, de **7 fájl nincs `gofmt`-ezve** (`cmd/seed/main.go`, `aws/client.go`, `aws/secrets.go`, `aws/s3_test.go`, `pkg/response/json.go`, `postgres/challenge_repo_test.go`, `postgres/user_repo_test.go`). Ezt egy CI-gate azonnal jelezné.
- **Javítás:** `go vet` + `golangci-lint`, `go test -race`, és Postgres service container a CI-ben, hogy a repo/integrációs tesztek valóban lefussanak.

#### TEST-02 · Közepes · Mock-nehéz tesztek, nincsenek handler- és integrációs tesztek
- A service tesztek a `pgx` réteget is mockolják (`mockDBPool`, `mockTx`). Ezek az **implementációt** tesztelik, nem a viselkedést. Valódi SQL-, tranzakciós és versenyhelyzeti hibát nem találnak meg. Ezért csúszhatott át a BUG-01 és a BUG-04.
- **Handler-szintű teszt nincs**, ezért csúszhatott át a BUG-02 (validációs tag).
- **Javítás:** `testcontainers-go` (valódi Postgres, valódi Redis, ha marad), és `httptest`-alapú endpoint tesztek a fő flow-kra.

#### TEST-03 · Alacsony · 1223 soros bash E2E
- A `tests/verify_infra.sh` a fő end-to-end ellenőrzés. Bashben, `curl`/`jq`-val ez törékeny és nehezen karbantartható. Érdemes Go integrációs tesztekre cserélni, a bash maradjon „smoke test”.
- *Futtatva:* a verifier a seed-adatokat előfeltételnek veszi, de maga nem seedel. Friss DB-n emiatt 3 „Seed” ellenőrzés bukik, amíg kézzel le nem fut a `make seed`.
- *Futtatva:* a verifier entrypointja (`docker-compose.yml:228`) a bemountolt repón futtatja a `dos2unix tests/verify_infra.sh`-t. Windows alatt ettől minden futás után **módosítottnak látszik egy követett fájl** a working tree-ben.
- Egyes ellenőrzések nem azt mérik, amit a nevük ígér: az „E2E Flow: leave updates leaderboard” a ranglista tartalmát nem nézi, ezért a BUG-01 mellett is PASS.

#### TEST-04 · Közepes · Piros és elavult tesztek *(✅ futtatva)*
- **Dátum-bomba a unit tesztekben:** a `log_service_test.go:460-489` (`TestLogService_SubmitDailyLog_TimezoneNormalized`) a challenge-ablakot `time.Now() ± 72 óra`-ra állítja, a naplódátum viszont fix `2026-04-15`. A teszt kb. 2026-04-18 óta bukik („log date must be within challenge timeframe”). **A DB nélküli `go test ./...`, és így a CI is, ma piros.** Ez nem a BUG-03 tünete, hanem rosszul megírt teszt: a dátumokat egymáshoz képest kell megadni.
- **Az integrációs tesztek március óta elavultak.** A CI skip-eli őket, ezért senki nem vette észre:
  - `TestChallengeRepo`: random `CreatorID`-val hoz létre challenge-et, ami a 000006-os migráció óta FK-hibát ad (`fk_challenges_creator`).
  - `TestUserRepo/Delete`: `(nil, nil)`-t vár, a repo viszont már `ErrNotFound`-ot ad.
  - `TestAWSServices/SQS`: a küldés sikeres, a 10 s-os long poll mégis 0 üzenetet ad, és ez **leállított workerrel is így volt**, vagyis nem a workerrel való verseny okozza (a pontos ok nincs feltárva). Ugyanazt a `fitchallenge-jobs` queue-t használja, mint a worker, ami önmagában is rossz minta. A teszt ezután védelem nélkül indexeli a `msgs[0]`-t, és **panic**-kel áll le.
- **A projekt verifier-e** seed után 85-ből 84-et teljesít. Az egy bukás valós bug (BUG-01).
- **Javítás:** relatív dátumok a tesztekben, minden integrációs teszt saját fixture-rel (user → challenge), saját queue a teszthez (vagy leállított worker), `require.Len` az indexelés előtt. Utána Postgres service a CI-be (TEST-01), hogy ez ne fordulhasson elő újra.

---

### 4.6 Dokumentáció és folyamat (DOC)

#### DOC-01 · Alacsony · README
- A README a `docs/local-setup.md`-re hivatkozik, ami nem létezik. A README „iOS + Go”-t említ, Androidot nem.

#### DOC-02 · Alacsony · Repó-zaj és folyamat
- `.github/skills/`: 42 AI skill fájl (kb. 79 KB) a repóban. Ezek nem a termék részei. Érdemes külön repóba vagy a user-szintű configba tenni őket.
- A devplan egy 130 KB-os ASCII `.txt` és 65 különálló `.md`. A státusz fájlnévben él (`- DONE.md`). Egyszerűbb lenne egy issue tracker (GitHub Projects) vagy egyetlen `ROADMAP.md` checklistával.
- A commit-stílus vegyes (`Day 7: …`, `feat(day31): …`, az utolsó `Implement P0/P1 hardening and reconciliation`).

---

## 5. Mi van rosszul felépítve, és hogyan csinálná egy profi

### 5.1 A fő tervezési problémák

1. **Infrastruktúra a termék előtt.** A terv első harmada AWS-emulációra, üzenetsorra, cache-re és proxyra ment el, miközben **egyetlen valódi user sem tud még bejelentkezni** (nincs valódi auth), és mobil kliens sincs. A klasszikus hiba: a skálázási problémákat előbb oldja meg, mint hogy a terméknek egyáltalán lennének userei.
2. **Elosztott rendszer egy fejlesztőre.** API, worker és WS külön binárisok, Redis, SQS és PG között dual-write. Minden extra komponens új hibamódot hoz (BUG-01). Egy profi MVP-ben ez **moduláris monolit**: egy bináris, egy adatbázis, háttérjobok ugyanabban a folyamatban.
3. **A kliens–szerver szerződés nincs tisztázva.** Időzóna, dátumformátum, lapozás, hibakódok, health-forrás modell: ezeket **a mobil kliens előtt** kell rögzíteni, mert utólag mindkét platformon és a backendben is törni fognak.
4. **A bizalmi határ rossz helyen van.** A rendszer a kliens által küldött metrikákra épít versenyt és díjakat. Ez elfogadható, de akkor a szerveroldali plauzibilitás-ellenőrzés, a visszamenőleges naplózás tiltása, a forrásadatok tárolása és a moderáció **alapfunkció**, nem a 58. napi extra.
5. **Életciklus és pénz/díj logika hiányzik.** Egy „challenge díjakkal” termék lényege a lezárás és a díjazás, ez viszont a tervben sem szerepel.

### 5.2 Javasolt célarchitektúra (MVP)

```
                ┌──────────────────────────────┐
 iOS / Android  │   1 Go bináris (moduláris)   │
 (1 kódbázis) ──►  HTTP API (OpenAPI)          │
   HTTPS        │  + háttér-worker (River)     │──► Postgres (EU, managed)
                │  + ütemező (életciklus)      │     - minden állapot
                └──────────┬───────────────────┘     - job queue (River)
                           │                          - leaderboard (index)
                           ├──► Objektumtár (S3 / R2) – presigned upload
                           ├──► Push: FCM (+APNs)
                           └──► E-mail: SES / tranzakciós szolgáltató (később)
```

- **Kimarad az MVP-ből:** Redis, SQS, LocalStack, külön WS service, nginx (TLS: a PaaS vagy Caddy adja).
- **Később visszahozható, mért igény alapján:** Redis (rate limit, cache), WebSocket vagy SSE (élő ranglista), külön worker deployment.
- **Profi eszközkészlet Go-hoz** (mind érett, széles körben használt):
  - `goose` vagy `golang-migrate`: migráció
  - `sqlc`: típusbiztos query-k, opcionális
  - `River`: Postgres-alapú job queue, tranzakcionális enqueue
  - `testcontainers-go`: integrációs tesztek
  - `golangci-lint`
  - OpenAPI: `oapi-codegen` vagy `huma`

### 5.3 Ami jó, és maradjon

- A rétegzés iránya, a paraméterezett SQL, a tranzakciós join, a DB constraint-ek, a scoring verziózása, a slog és a request ID, a graceful shutdown, a válaszboríték.
- A Go, a Gin és a Postgres jó választás. Nem kell újraírni.

---

## 6. Javaslatok a backend kódhoz prioritás szerint

| # | Teendő | Megoldja |
|---|---|---|
| 1 | Indítható dev stack: pinelt image-ek, PG18 mount/`PGDATA`, `curl` nélküli healthcheck, `.gitattributes` | OPS-07 |
| 2 | Zöld tesztek: relatív dátumok, integrációs fixture-ök, külön teszt-queue | TEST-04 |
| 3 | Fail-closed config: `LoadConfig() (*Config, error)`, kötelező secretek, ismeretlen `APP_ENV` → hiba | SEC-01, SEC-02, OPS-02 |
| 4 | `register-dev` explicit flag mögé, participant role-lal | SEC-01 |
| 5 | `X-Verifier-ID` törlése, `SetTrustedProxies`, `Recovery` előre, per-user limit | SEC-03 |
| 6 | `required` tag levétele az int metrikákról, handler teszt | BUG-02 |
| 7 | Redis leaderboard és napi lock elhagyása (vagy javítása), PG index `(challenge_id, current_score DESC, user_id)` | BUG-01, BUG-07, ARCH-01 |
| 8 | Napló insert és score update egy tx-ben, egységes score típus | BUG-05, BUG-06 |
| 9 | Célzott `UPDATE` a cover uploadnál | BUG-04 |
| 10 | Időzóna-szerződés: helyi `YYYY-MM-DD` + user timezone, csak ma/tegnap | BUG-03, BUG-09 |
| 11 | Tipizált domain hibák és egy `mapError` | BUG-11, SEC-07, ARCH-03 |
| 12 | Draft-szűrés és kurzor-lapozás | SEC-08, ARCH-07 |
| 13 | Életciklus: státusz a dátumokból, plusz finalize job | BUG-08 |
| 14 | Outbox/River az eseményekhez, fan-out a workerben | ARCH-01, ARCH-04 |
| 15 | Valódi auth: Apple + Google ID token ellenőrzés (JWKS), DB-ben tárolt, forgatott refresh token | SEC-04, BUG-15 |
| 16 | Prod Dockerfile, TLS-képes DB/Redis config, EU régió | OPS-01, OPS-03 |
| 17 | CI: gofmt, vet, lint, race, Postgres service | TEST-01 |

---

## 7. Reális-e a devplan?

### PLAN-01 · Kritikus · Az Android teljesen hiányzik
- A `.docs` alatt **0 találat** van az „android” szóra. A 35–65. nap SwiftUI, SwiftData, HealthKit, `URLSessionWebSocketTask` és XCTest. A terv második fele ebben a formában nem a kitűzött célt (iOS + Android) szolgálja.

### PLAN-02 · Magas · Hiányzó munkacsomagok
A tervben egyáltalán nem szerepel, pedig store-kiadáshoz kell:
- **Élesítés:** hosting, domain, TLS, managed DB, backup, staging környezet, CI/CD.
- **Push notification** (APNs és FCM). Mobil appnál ez a fő visszacsatolási csatorna, fontosabb, mint az e-mail vagy a WebSocket.
- **Store-folyamat:**
  - Apple Developer és Google Play fiók
  - TestFlight, Play internal/closed testing
  - Store listing, képernyőképek
  - Privacy nutrition label (Apple), Data safety (Google)
  - Health-adat deklarációk
  - Review-körök
- **Jog/GDPR:** adatvédelmi tájékoztató, ÁSZF, a challenge/díj szabályzata, egészségügyi adat kifejezett hozzájárulása, adattörlés (a 63. nap részben lefedi).
- **Android-specifikus:** Health Connect integráció és jogosultság-deklaráció, Google Sign-In, FCM.
- **Moderáció/admin:** gyanús naplók kezelése, challenge-ek moderálása, díjak kiadása.
- **Megfigyelhetőség és crash reporting**, analitika.
- **Lokalizáció** (HU/EN), ha nem csak magyar közönségnek szól.

### PLAN-03 · Közepes · Irreális napbecslések a hátralévő részben
Példák, ha valaki nem iOS-fejlesztő háttérrel indul:
- „Offline cache (SwiftData)” 1 nap. A konfliktuskezeléses offline szinkron (pending upload, retry, deduplikáció) reálisan 3–5 nap.
- „Sign in with Apple + Production Config” 1 nap. Kliens, backend token-ellenőrzés, fiókösszekapcsolás, prod deploy és Apple fiók-adminisztráció együtt 3–5 nap.
- „HealthKit modul” 1 nap + „összekötés” 1 nap. A jogosultságok, a forrásszűrés, a manuális bevitel kiszűrése és a háttérfrissítés két platformon reálisan 1–2 hét.
- A „WebSocket iOS kliens + élő animációk” 1 napra van tervezve, de ennek a termékértéke kicsi (lásd 8.1).

### PLAN-04 · Közepes · A „Backend MVP kész” mérföldkő félrevezető
- A 34. nap után a terv szerint a backend kész, valójában viszont hiányzik a valódi auth, a WS, a notifikáció, az anti-cheat, az életciklus, a GDPR és a deploy. Ezek a mobil fázisok közé szórva jönnének, ami a mobil munkát folyamatosan blokkolná.

### Becslés *(szakmai becslés, nem mért adat)*
A „tervnap” itt a terv saját egysége: kb. 4–6 fókuszált óra.

| Munkacsomag | Becslés (tervnap) |
|---|---|
| Backend javítások és egyszerűsítés (6. fejezet 1–14. pont) | 8–12 |
| Valódi auth (Apple + Google) és staging deploy | 6–10 |
| Mobil alap (auth, lista, részletek, join, kézi napló, ranglista, profil), cross-platform | 20–30 |
| Health integráció (HealthKit + Health Connect) és plauzibilitás-ellenőrzés | 8–14 |
| Push, értesítési központ, creator flow | 8–12 |
| GDPR/jog, store-beadás, béta, polish | 10–20 |
| **Összesen** | **kb. 60–100** |

Ez kb. a terv hátralévő 31 napjának **2–3-szorosa**, viszont két platformot és tényleges store-kiadást fed le. Natív kétplatformos fejlesztéssel (SwiftUI + Kotlin) a mobil sorok nagyjából duplázódnak.

---

## 8. Optimálisabb stack?

### 8.1 Backend: a Go maradjon, a körítés egyszerűsödjön

| Komponens | Most | Javaslat MVP-re | Indoklás / trade-off |
|---|---|---|---|
| Nyelv/framework | Go + Gin | **Marad** | A meglévő kód jó alap. A hibák nem nyelvi eredetűek |
| Adatbázis | Postgres 18 | **Marad**, managed, EU régió | Egy igazságforrás |
| Leaderboard | Redis ZSET + PG fallback | **Csak PG** (`ROW_NUMBER()` + index) | Közösségi challenge-ek, résztvevőnként napi egy írás. A PG ezt bőven bírja, és megszűnik a BUG-01 osztály. Ha egy challenge ~100k+ résztvevős lesz, akkor érdemes újragondolni |
| Napi lock | Redis SETNX | **Törlés** (a DB UNIQUE elég) | BUG-07 |
| Rate limit | Redis | In-process (`x/time/rate`), vagy az edge/LB | Egy példánynál elég. Több példánynál visszajöhet a Redis |
| Üzenetsor | SQS (LocalStack) | **River** (Postgres-alapú job queue) | Tranzakcionális enqueue (= outbox), eggyel kevesebb szolgáltatás. Trade-off: a DB terhelése nő, de MVP-méretben ez elhanyagolható |
| E-mail | SES (LocalStack) | Később, push után | Mobil appnál a push a fő csatorna |
| Push | – | **FCM** (iOS és Android is), vagy az Expo Push szolgáltatás | Hiányzik a tervből |
| Objektumtár | S3 (LocalStack) | S3 vagy Cloudflare R2, **presigned upload**, dev-ben MinIO | A LocalStack Pro függőség megszűnik |
| Valós idő | WS service (placeholder) | **Kimarad**, helyette pull-to-refresh + push rangváltozáskor | Napi egyszeri naplózás mellett a <100 ms-os élő frissítés kis értéket ad, de nagy komplexitással jár |
| Proxy/TLS | nginx | A PaaS-ból, vagy Caddy (automatikus TLS) | Kevesebb konfiguráció |
| Hosting | – | Egy kis VM (Docker + Caddy) vagy PaaS (pl. Fly.io, Render, Railway) + managed Postgres, **EU régióban** | Árak és régiók: **ellenőrizendő** |
| Auth | Saját JWT, csak dev | Saját: Apple + Google ID token (JWKS) + DB session. **Vagy** managed (Firebase Auth / Supabase Auth / Cognito) | Saját megoldás: teljes kontroll, több munka. Managed: gyors, de vendor-függés és GDPR-mérlegelés |

**Teljes stackcserét (pl. BaaS-ra, mint Supabase/Firebase) nem javaslok.** Egy nulláról induló projektnél reális opció lenne, de a meglévő Go backend értékesebb, mint amennyit egy csere megtakarítana.

### 8.2 Mobil: egy fejlesztő, két platform, egészségügyi adat

| Szempont | Natív ×2 (SwiftUI + Kotlin/Compose) | **React Native + Expo** | **Flutter** | Kotlin Multiplatform (+ Compose MP) |
|---|---|---|---|---|
| Kódbázisok száma | 2 | 1 | 1 | 1 logika + 1–2 UI |
| Munka két platformra | ~2× | ~1.2–1.4× | ~1.2–1.4× | ~1.4–1.7× |
| HealthKit + Health Connect | Natív API, teljes kontroll | Közösségi modulok (pl. `react-native-health`, `@kingstinct/react-native-healthkit`, `react-native-health-connect`) *ellenőrizendő* | `health` package (mindkét platform) *ellenőrizendő* | Natív API-k expect/actual-lal |
| Háttér-szinkron, forrás- és manuális bevitel szűrés | Teljes | Modulfüggő, *ellenőrizendő* | Package-függő, *ellenőrizendő* | Teljes (natív hívás) |
| iOS build **Mac nélkül** | ❌ | ✅ EAS Build (felhő) | Részben: felhő CI (Codemagic, GitHub macOS runner) | Részben: felhő CI |
| Windows on ARM64 dev gép | Android Studio ARM64 támogatása *ellenőrizendő* | Node, Expo és EAS működik. Fizikai Android eszközön tesztelhető | Flutter SDK és Android emulátor ARM64-en *ellenőrizendő* | Android Studio-függő, *ellenőrizendő* |
| Animációk, „prémium” UI | Legjobb | Jó (Reanimated) | Nagyon jó | Jó |
| Típusos API kliens OpenAPI-ból | Swift + Kotlin generátor | TS generátor (érett) | Dart generátor | Kotlin generátor |
| Tanulási görbe (ha nincs mobil háttér) | 2 nyelv, 2 ökoszisztéma | TS/React | Dart | Kotlin + Swift interop |

**Javaslat: React Native + Expo (development builddel, EAS Build/Submit).** Flutter szoros második.

Az Expo mellett szól:
- iOS build és store-beküldés Mac nélkül, ami a jelenlegi Windows ARM64 gépen fontos.
- Fizikai eszközre telepíthető development build HealthKit-tel (az Expo Go **nem** elég, custom dev client kell).
- Beépített push szolgáltatás és OTA frissítés.
- TS-kliens generálható OpenAPI-ból.

A Flutter akkor jobb, ha az egyedi, animáció-heavy UI a fő szempont, vagy ha a Dart/Flutter már ismerős.

**Döntés előtti kötelező ellenőrzés (1–2 nap spike):** a kiválasztott health modul tudja-e:
1. iOS-en a lépés, aktív energia és aktív perc lekérdezését napi aggregátumként, a forrás és a `wasUserEntered` szerinti szűréssel;
2. Androidon ugyanezt Health Connect-ből;
3. háttérfrissítést (iOS background delivery), ha a termék ezt igényli.

Ezek a 2026-os állapotban **ellenőrizendők**, mert a modulok érettsége gyorsan változik.

A **natív SwiftUI-only** jelenlegi terv csak akkor indokolt, ha az Android tudatosan későbbre (pl. v2-re) tolódik. Ekkor is a backend-szerződést (OpenAPI, időzóna, forrásmodell) eleve platformsemlegesen kell kialakítani.

---

## 9. Kell-e MacBook az iOS miatt?

- **Natív SwiftUI (a mostani terv):** **igen, kötelező.** Az Xcode csak macOS-en fut. A build, az aláírás, a szimulátor, a HealthKit-debug fizikai eszközön és az Instruments mind Mac-et igényel.
- **React Native + Expo:** **nem kötelező.**
  - Az EAS Build felhőben buildeli és aláírja az iOS appot, az EAS Submit beküldi az App Store Connectbe.
  - Fizikai iPhone-ra development build telepíthető (regisztrált eszköz kell, ad-hoc provisioning).
  - Amit **elveszítesz Mac nélkül:** iOS szimulátor, Xcode-os natív debug, Instruments. Ritka natív modul-hibáknál ezek nagyon hiányozhatnak.
- **Flutter / KMP:** buildelni felhő CI-vel lehet (Codemagic, GitHub Actions macOS runner, bérelt cloud Mac). Az iOS-specifikus plugin-hibák debugolása Mac nélkül nehézkes, ezért Mac **erősen ajánlott**.
- **Gyakorlati javaslat:**
  - Expo esetén **most nem kell Mac**.
  - A store-beadás előtti fázisra (béta, Sign in with Apple, push, HealthKit finomhangolás) érdemes egy **belépő szintű Apple Silicon Mac**-et beszerezni (pl. Mac mini vagy használt MacBook Air M-szériás géppel). Ez sok órát spórol.
  - Mac nélkül bérelt cloud Mac is áthidaló megoldás lehet.
  - *Konkrét árak és csomagok: ellenőrizendő.*
- **Mac-től függetlenül kell:**
  - Apple Developer Program: éves díjas, a 64. nap $99/évet említ, *ellenőrizendő*.
  - Google Play Console: egyszeri regisztrációs díj, *ellenőrizendő*.
  - Legalább egy fizikai iPhone és egy Android eszköz a health-adatokhoz.

---

## 10. Store-, jogi és GDPR-szempontok (tervezési input)

*Az alábbiak a tervezéshez szóló figyelmeztetések, nem jogi tanácsadás. A pontos szabályokat ellenőrizni kell.*

- **Egészségügyi adat = különleges kategóriájú személyes adat** (GDPR 9. cikk):
  - Kifejezett hozzájárulás kell, valamint adattakarékosság, meghatározott megőrzési idő és nagy valószínűséggel adatvédelmi hatásvizsgálat (DPIA).
  - Hosting és feldolgozók EU-ban (OPS-03), adatfeldolgozói szerződésekkel.
- **Apple:**
  - HealthKit adat nem használható hirdetésre, és nem adható el. Kell adatvédelmi tájékoztató és világos usage description.
  - Az appon belül kell fióktörlés.
  - Ha harmadik féltől származó login van (pl. Google), privacy-barát alternatív login is kell (a Sign in with Apple ennek megfelel).
  - Versenyeknél és díjaknál hivatalos szabályzat kell, és jelezni kell, hogy az Apple nem szponzor.
  - *(App Store Review Guidelines 5.1.1, 5.1.3, 4.8, 5.3: ellenőrizendő az aktuális szöveg.)*
- **Google Play:**
  - A Health Connect jogosultságokhoz deklaráció és indoklás kell, plusz Data safety űrlap és fióktörlési lehetőség (appon belül és weben is). *(Ellenőrizendő.)*
- **Díjak/nyeremények:** valódi értékű díjnál a játék/promóció jogi keretei (szabályzat, adózás, sorsolás vagy teljesítmény alapú díjazás) **jogi ellenőrzést** igényelnek.
- **Leaderboard privacy:** becenév vagy valódi név, avatar láthatósága, kiskorúak. Ezt dönteni kell, mielőtt a ranglista API kibővül (ARCH-07).

---

## 11. Javasolt újratervezett roadmap

> **Részletes, heti/napi bontású terv:** [`DEVPLAN.md`](DEVPLAN.md) / [`devplan.html`](devplan.html). Ez a fejezet ennek a vázlata; eltérés esetén a DEVPLAN az irányadó.

Az elv: **„walking skeleton” élesben, minél korábban.** Egy vékony, de végig működő szelet kerüljön TestFlightra és Play internal testingre, és arra épüljön a többi.

1. **0. fázis: döntések (2–4 nap)**
   - Mobil stack spike (8.2): health modulok mindkét platformon, és az Android emulátor/eszköz működése a Windows ARM64 gépen.
   - API szerződés: OpenAPI v0, dátum/időzóna, lapozás, hibakódok, forrásmodell.
   - Infra-egyszerűsítés eldöntése (8.1).
2. **1. fázis: backend stabilizálás (8–12 nap):** a 6. fejezet 1–14. pontja.
3. **2. fázis: valódi auth és staging (6–10 nap):** Apple és Google login, sessionök, prod Dockerfile, EU hosting, TLS, CI/CD, crash/monitoring alapok.
4. **3. fázis: mobil walking skeleton (10–15 nap):** login, challenge lista, részletek, join, **kézi** napló, egyszerű ranglista. Kimenet: TestFlight és Play internal build.
5. **4. fázis: health integráció (8–14 nap):** HealthKit és Health Connect, forrásszűrés, plauzibilitás-ellenőrzés, csak ma/tegnap naplózható.
6. **5. fázis: engagement (8–12 nap):** push (rangváltozás, napi emlékeztető), értesítési központ, creator flow, challenge-életciklus és díjazás.
7. **6. fázis: kiadás (10–20 nap):** GDPR (törlés, export, hozzájárulás), jogi szövegek, store listing, béta-visszajelzések, polish, akadálymentesség.
8. **Utána, mért igény alapján:** valós idejű ranglista (SSE/WS), Redis, külön worker, e-mail.

---

## 12. Mielőtt folytatod: sorrendben

1. ~~**`.env` áthozatala a `.env.example` kulcsai szerint**~~ *Kész, a kulcsok egyeznek.* Még hiányzik az `APP_ENV` és az `S3_PUBLIC_URL`, és érdemes egy legalább 32 byte-os, véletlenszerű `JWT_SECRET`-et használni (OPS-02, SEC-02).
2. **Indítható dev stack** (OPS-07). E nélkül tiszta gépen semmi nem fut.
3. **Zöld tesztek** (TEST-04), hogy a további javításoknak legyen biztonsági hálója.
4. **Fail-closed auth és config** (SEC-01, SEC-02, SEC-03).
5. **Mobil stack döntés** (8.2 spike). Ez **újraírja a 35–65. napot**, ezért előbb kell eldönteni, mint bármilyen iOS-kódot.
6. **A leaderboard ügye:** a Redis elhagyása vagy a BUG-01 javítása, valamint a BUG-02 és BUG-03 javítása handler-tesztekkel.
7. **OpenAPI szerződés** a kliensmunka előtt: dátum/időzóna, lapozás, ranglista-elemek névvel és avatarral, hibakódok.
8. **Devplan újraírása** a 11. fejezet szerint, Android-, deploy-, push-, store- és jogi munkacsomagokkal.
9. Ha mindez megvan: **CI megerősítése** (TEST-01), majd jöhet a mobil walking skeleton.

---

## Függelék A: Hivatkozott fájlok

- Belépési pontok: `backend/cmd/{api,worker,ws,migrate,seed,leaderboard-rebuild}/main.go`
- DI és routing: `backend/internal/app/app.go`
- Config: `backend/internal/config/config.go`
- Szolgáltatások: `backend/internal/domain/services/{challenge,log,leaderboard,scoring}_service.go`
- Adapterek: `backend/internal/adapter/postgres/*.go`, `backend/internal/adapter/redis/*.go`, `backend/internal/aws/*.go`
- HTTP: `backend/internal/handler/http/*.go`, `backend/internal/handler/http/middleware/*.go`
- Séma: `backend/migrations/000001…000009`
- Infra: `docker-compose.yml`, `infra/docker/{nginx,postgres,redis}/*`, `infra/localstack/init-aws.sh`
- CI: `.github/workflows/ci.yml`
- Terv: `.docs/Community_Fitness_Challenge_Dev_Schedule.txt`, `.docs/Comm_Fitness_Challenge_Backend_Build_Config.txt`, `.docs/Dev Plan/*.md`

## Függelék B: Az audit korlátai
- **Ami futtatva lett** (2026-12-16, Windows 11 ARM64, Go 1.27.5, Docker 29.10):
  - build, vet, gofmt, unit tesztek;
  - a teljes compose stack (ideiglenes, repón kívüli override-dal, lásd OPS-07), migrációk, seed;
  - a projekt verifier-e és a Go integrációs tesztek az `api` konténerben;
  - élő curl-próbák (SEC-01, SEC-03, BUG-01, BUG-02, BUG-03).
- **Ami nem lett futtatva, illetve továbbra is csak kódolvasáson alapul:**
  - versenyhelyzetek (BUG-04, BUG-05, BUG-14): terhelés alatti reprodukciót nem csináltam;
  - BUG-12 (séma és modell eltérések);
  - `-race`: nem futott, mert sem a hoston, sem a dev image-ben nincs cgo/`gcc`.
- **Mellékhatás:** a futtatás a lokális dev adatbázisba (`community-fitness-challenge_postgres-data` volume) seed- és tesztadatokat írt. Ha tiszta DB kell, a volume törölhető.
- **HTML-nézet:** vizuálisan nem ellenőrizve, mert a Brave headless (`--headless` és `--headless=new`, külön profillal) ezen a gépen kimenet nélkül beragadt. Ellenőrizve: a beágyazott JS szintaxisa, továbbá az, hogy a HTML és az MD azonos finding-ID-ket és súlyosságokat tartalmaz (49 db, nincs duplikátum).
- A külső tényeket (store-szabályok, árak, a mobil health modulok képességei, platformtámogatás Windows ARM64-en) **nem ellenőriztem online**, ezért „ellenőrizendő” jelölést kaptak.
