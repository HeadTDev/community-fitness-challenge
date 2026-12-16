# Community Fitness Challenge – Fejlesztési terv (v2)

**Dátum:** 2026-12-16  
**Alapja:** docs/AUDIT.md (49 megállapítás, 2026-12-16-án futtatással is ellenőrizve)  
**Státusz:** Javaslat. A H2-es döntési kapuknál (mobil stack, hosting, auth) felülvizsgálandó.  
**Párhuzamos nézet:** [`devplan.html`](devplan.html): ugyanez a tartalom kipipálható napokkal és szűrőkkel.

---

## 0. Röviden: mivel kezdj?

Se nem „előbb minden backend bug”, se nem „azonnal UI”. A helyes sorrend:

1. **1. hét – a projekt induljon el, és a tesztek legyenek zöldek.** Ma tiszta gépen a stack nem indul el (OPS-07), és a CI piros lenne (TEST-04). Erre semmit nem érdemes építeni. Ugyanezen a héten zárjuk be a három biztonsági rést, amit élőben reprodukáltunk (SEC-01/02/03).
2. **2. hét – döntések és az API-szerződés befagyasztása.** A mobil stack (spike alapján), valamint a dátum/időzóna, a ranglista, a lapozás és a hibakódok formája. Ha ez a UI előtt nincs meg, a UI-t újra kell írni.
3. **3. hét – csak azok a backend-javítások, amelyek a szerződést vagy az adatot érintik:** a leaderboard Postgresre kerül (ez maga a BUG-01 javítása), az időzóna, a 0 értékű metrikák, a hibakódok és a lapozás.
4. **4. hét vége – kattintgatható app a saját telefonodon** (Expo Go vagy dev build, lokális backenddel). Ami a klienst nem érinti (River, MinIO, goose, a compose karcsúsítása), az csak az első UI **után** jön (6. hét).

A Mac a **9. héttől**, a HealthKit-munkától lesz igazán megtérülő fő gép. Addig a Windows-gép, két fizikai telefon és a felhős EAS build elég (részletek a 4. fejezetben).

---

## 1. Feltételezések és mértékegységek

- **Tervnap** = 4–6 fókuszált munkaóra (ugyanaz, mint az auditban). **Sprint** = 1 hét = 5 tervnap. A napokat N1–N5 jelöli, a heteket H1–H18.
- **Terjedelem:** 18 sprint (90 tervnap) és 2 puffer-sprint (10 tervnap). Ez az audit 60–100 tervnapos becslésének felső része, mert két platformot, store-kiadást, jogi munkát és bétát is tartalmaz.
- **Naptári átváltás:** teljes munkaidőben (5 tervnap/hét) kb. 4,5–5 hónap. Félállásban (kb. 2,5 tervnap/hét) kb. 8–9 hónap. Esti és hétvégi tempóban (kb. 1,5 tervnap/hét) kb. 13–15 hónap.
- **Egy fejlesztő, AI-asszisztenciával.** Az AI a backend- és boilerplate-részeket gyorsíthatja, az eszközös tesztelést, a store-folyamatot, a jogi részt és a review-várakozást nem.
- **Részletesség:** H1–H8 napi bontású, végrehajtható terv. H9-től a napok irányt adnak, és minden sprint elején finomodnak, mert a H2-es döntések és a valós tapasztalat még változtathat rajtuk.
- **Viszony a régi tervhez:** ez a terv váltja ki az audit 7. (becslés) és 11. (roadmap) fejezetét, valamint a `.docs/Dev Plan` 35–65. napját. A régi tervet archiváljuk (H2), és nem szerkesztjük tovább.
- **Eltérés az audit 11. fejezetétől:** a kattintható app (H4) a valódi auth és a staging (H7–H8) **elé** került. Lokálisan a dev-login is elég ahhoz, hogy értelmes legyen kipróbálni, és így már 4 hét után van mit kattintgatni.

---

## 2. Alapelvek

- **Szerződés előbb, kliens utána.** Az OpenAPI-spec a forrás. Változás csak tudatosan, verziózva történhet.
- **Minden javítás regressziós teszttel érkezik.** Az audit élő reprodukciói (SEC-01, SEC-03, BUG-01, BUG-02, BUG-03) automatizált tesztként maradnak meg.
- **Nem foltozunk olyat, amit később kivezetünk.** A Redis-leaderboard hibáját nem javítjuk, hanem kivezetjük. A LocalStackbe az indíthatóságon túl nem fektetünk.
- **Függőleges szeletek.** Minden sprint végén működő, kipróbálható állapot van (backend + kliens + teszt).
- **Heti ritmus:** az N5 mindig tartalmaz regressziót, demót (magadnak, telefonon) és a terv frissítését.
- **Definition of Done (minden feladatra):** a kód kész; a teszt megvan és zöld; a CI zöld; az OpenAPI és a README frissítve, ha érintett; kis, conventional commit.
- **Csak mért igényre bővítünk.** Az élő ranglista, a Redis, a külön worker-skálázás és az e-mail az „Utána” listán van, nem az MVP-ben.

---

## 3. Stack-döntések

Mérce: csak ott cserélünk, ahol a csere **nagy minőségi, sebességbeli vagy biztonsági nyereséget** hoz. Minden sor mellett ott a költség és a döntés.

| Komponens | Most | Új | Nyereség | Költség | Döntés | Mikor |
|---|---|---|---|---|---|---|
| Mobil kliens | Natív SwiftUI-terv (csak iOS) | **React Native + Expo (TypeScript)**; tartalék ág: Flutter | Egy kódbázis két platformra (kb. 1,2–1,4× munka 2× helyett); iOS build Mac nélkül (EAS); OTA-frissítés; típusos kliens az OpenAPI-ból | A health modulok közösségiek (spike kell); natív finomhangolásnál korlátok | ✅ Csere (az Android miatt kötelező) | Döntés H2, kód H4-től |
| Leaderboard + napi lock | Redis ZSET + SETNX + PG fallback | **Postgres** (index + window function), DB UNIQUE | Egy igazságforrás: megszűnik a BUG-01/07/14 hibaosztály | Nagy terhelésnél később cache kellhet (mért igény esetén) | ✅ Csere | H3 |
| Háttérmunka (queue) | SQS (LocalStack) + külön worker | **River** (Postgres job queue) | Tranzakcionális enqueue = outbox (ARCH-01); nem vesznek el események; nincs licencfüggés | Új könyvtár (kb. 0,5–1 nap tanulás) | ✅ Csere | H6 |
| AWS-emuláció, fájltárolás | LocalStack Pro (tokenes; 2026.12 óta a community image is) | Dev: **MinIO**; prod: S3-kompatibilis EU tároló | Mérten igazolt: friss gépen eltört (OPS-07), licenckockázat (OPS-04); az S3 API marad | Minimális | ✅ Csere | H6 |
| E-mail | SES (LocalStack) | MVP-ből kimarad; később EU-s tranzakciós szolgáltató | Kevesebb komponens és PII (SEC-06) | E-mail-értesítés csak később | ✅ Kivezetés | H6 |
| Valós idő | Külön WS service (placeholder) | Kimarad: pull-to-refresh + push | Nagy komplexitás, napi kadenciánál kis érték | Nincs élő ranglista v1-ben | ✅ Kivezetés | H6 |
| Proxy, TLS | nginx (dev) | Dev: nincs; prod: a PaaS TLS-e (vagy Caddy) | Kevesebb konfiguráció; a SEC-09-es `/assets/` proxy megszűnik | – | ✅ Kivezetés | H6 / H8 |
| Rate limit | Redis sliding window | In-process limiter (egy példány), per-user az autentikált route-okon | Megszűnik a Redis-függés | Több példánynál újra kell gondolni | ✅ Csere | H6 |
| Migrátor | Saját | **goose** (embed, lock, explicit up/down) | Megszűnik a BUG-13 (elgépelés → rollback), van lock | Kis átírás (9 migráció) | ⚠️ Ajánlott (olcsó, adatbiztonság) | H6 |
| Auth | Saját JWT, csak dev-auth | Marad saját, **bővítve**: Apple/Google ID token (JWKS) + DB session + forgatott refresh | Kontroll, EU-s adatrezidencia, nincs vendor lock-in | 3–5 nap saját munka | 🔁 Nem csere, bővítés. Managed auth csak akkor, ha a H7 csúszik | H7 |
| API-szerződés | Postman collection | **OpenAPI 3.1, spec-first** + kódgenerálás (Go-típusok, TS kliens) | A kliens és a szerver eltérése fordításkor kiderül | A spec karbantartása | ✅ Új eszköz | H2 |

### Ami marad (nem éri meg cserélni)

- **Go + Gin, Postgres, pgx/v5, slog, golang-jwt**, a rétegzett felépítés és a verziózott scoring. A hibák nem a nyelvből vagy a frameworkből jöttek.
- *Megfontolva, elvetve:* Gin → chi/Echo/Fiber (nincs mérhető nyereség); pgx → sqlc (később opcionális, nem blokkol); Go → BaaS (Supabase/Firebase): az újraírás többe kerül, mint amennyit hoz, és health adatnál az EU-s rezidencia fontos; natív ×2: kétszeres munka, és azonnal Mac kell.

### Mobil stack részletei (ha a H2-es spike az Expót igazolja)

- Expo SDK (aktuális), **Expo Router**, TypeScript strict mód, **TanStack Query** (cache, újrapróbálás, offline olvasás).
- API kliens: `openapi-typescript` + `openapi-fetch` (generált típusok). Tokenek: `expo-secure-store`.
- Login: `expo-apple-authentication`, `@react-native-google-signin/google-signin`. Push: `expo-notifications` (Expo Push vagy közvetlen FCM/APNs: ADR-ben).
- Health: HealthKit, pl. `@kingstinct/react-native-healthkit`; Health Connect, pl. `react-native-health-connect` (mindkettő *ellenőrizendő* a spike-ban).
- i18n: `i18next` + `expo-localization`. Hibakövetés: `@sentry/react-native`. Tesztek: Jest + React Native Testing Library, **Maestro** E2E.
- Build és kiadás: **EAS Build / Submit / Update** (felhőben, Mac nélkül is).
- *Tartalék ág (Flutter):* ha a spike-ban az Expo health modulok elbuknak. Ekkor a Mac a H4-től kell, és a H4–H5 napjai Flutterre fordítódnak, a sorrend változatlan.

---

## 4. Mac: hol kell, és mikortól

| Feladat | Kell Mac? | Megjegyzés |
|---|---|---|
| Go backend, Docker, adatbázis | Nem | Windowson is megy |
| Expo JS/TS fejlesztés, Expo Go fizikai iPhone-on | Nem | Expo Go-ban natív modul (health, Apple login) nem fut |
| iOS dev build, TestFlight-feltöltés | Nem | EAS Build + Submit a felhőben; Apple Developer tagság kell |
| Android fejlesztés | Nem | Fizikai Android eszköz; az emulátor Windows ARM64-en *ellenőrizendő* (H1 kapu) |
| iOS Simulator, Xcode-debug, Instruments | **Igen** | Natív hibák, teljesítmény, store-képernyőképek |
| HealthKit natív debug, entitlementek | **Erősen ajánlott** | EAS + fizikai iPhone mellett is megy, de lassú a visszacsatolás |
| Maestro E2E iOS-en | **Igen** | iOS Simulator kell (*ellenőrizendő*) |
| Lokális iOS build (EAS-várólista nélkül) | **Igen** | Gyorsabb iteráció |

### Idővonal és döntési kapuk

- **H1–H8: Windows a fő gép** + egy fizikai iPhone és egy Health Connect-képes Android telefon. iOS-buildek az EAS felhőn.
- **Kapu G1 (H1/N5):** fut-e az Android emulátor a Windows ARM64 gépen? Ha nem, fizikai Androiddal dolgozol; a Mac előrehozása opcionális.
- **Kapu G2 (H2/N2):** ha a spike Fluttert hoz, a Mac a H4-től kell (lokális iOS build).
- **Kapu G3 (H8 vége): Mac beszerzése.** A H9-től a HealthKit, az iOS push és a store-anyagok miatt **a Mac legyen a fő gép**. Egy Apple Silicon Macen egyszerre fut az iOS Simulator és az arm64 Android emulátor, így innentől egy gépen van minden. A Windows tartalék marad.
- **Ha a Mac csúszik:** EAS + fizikai iPhone mellett a kiadásig el lehet jutni, de a HealthKit- és a push-hibák debugolása lassabb, és az iOS-es Maestro kimarad.

### Ajánlott konfiguráció

- Apple Silicon, **legalább 16 GB RAM** (ajánlott 24 GB vagy több: Docker + Xcode + emulátor egyszerre), **legalább 512 GB SSD** (Xcode, simulatorok, Android SDK).
- Asztali munkához egy Mac mini elég, mobilitáshoz MacBook Air/Pro. Árak: *ellenőrizendő*.

### Átállási checklist (H9/N1, fél nap)

1. Xcode + Command Line Tools, Homebrew, Go (a `go.mod` szerinti verzió), Docker (Desktop vagy OrbStack), Node LTS, Watchman, Android Studio + arm64 emulátor, EAS CLI, Maestro.
2. Repo klónozása; a `.env` átvitele **jelszókezelővel**, ne chaten vagy e-mailben.
3. `make up` friss gépen, üres volume-okkal: ez egyben az OPS-07-javítás végső próbája. Utána `make test`.
4. iOS dev build a simulatoron és az iPhone-on, Android dev build az emulátoron. Sentry- és EAS-login.

---

## 5. Külső átfutási idők (korán indítsd!)

Ezek naptári időt visznek el, nem munkaidőt. Mind *ellenőrizendő* a hivatalos oldalakon, mert a szabályok változnak.

| Tétel | Mikor indítsd | Mire kell | Megjegyzés |
|---|---|---|---|
| Fizikai eszközök (iPhone + Android) | H1 | Expo Go, dev buildek, health | Androidon Health Connect-támogatás kell |
| Apple Developer Program | H2 (legkésőbb H5) | iOS dev build eszközre, Sign in with Apple, TestFlight | Éves díj; egyéni vagy céges fiók (díjas versenyeknél jogi kérdés) |
| Google Play Console | H2 | Internal és closed testing, kiadás | Egyszeri díj, személyazonosság-ellenőrzés |
| Tesztelők toborzása | H8 | Play closed testing (H12-től) | Új személyes fióknál a production előtt minimális létszámú, kb. 14 napos closed test lehet kötelező (*ellenőrizendő*) |
| Adatvédelmi tájékoztató (URL) | v0: H8, v1: H14 | Store-felületek, health-jogosultságok | Publikus URL kell |
| Health Connect-jogosultság deklaráció | H10 | Play kiadás health adattal | Átfutási idő *ellenőrizendő* |
| TestFlight külső teszt (Beta App Review) | H12 | Külső béta | Első alkalommal review kell |
| Jogi átnézés (ÁSZF, verseny-szabályzat, díjak) | H13–H14 | Kiadás | Külső szakember |
| Mac | Döntés H8 végén | H9-től fő gép | Lásd 4. fejezet |

---

## 6. Mérföldkövek és áttekintés

| ID | Mikor | Mérföldkő | Elfogadási feltétel |
|---|---|---|---|
| M0 | H1 vége | Indítható, zöld, fail-closed backend | Friss klónból `make up` + `make test` zöld; a SEC-01/02/03 reprodukciók már nem működnek |
| M1 | H2 vége | Döntések + OpenAPI v0 befagyasztva | ADR-0001…0005 elfogadva; fiókigénylések elindítva |
| M2 | H4 vége | **Első kattintható app** | Mindkét telefonon: login → lista → részletek → join → napló, lokális backenddel |
| M3 | H8 vége | Belső teszt build store-csatornán | Staging HTTPS-en, valódi login, TestFlight internal + Play internal |
| M4 | H11 vége | Health mindkét platformon | HealthKit + Health Connect szinkron, plauzibilitás, méltányos scoring |
| M5 | H13 vége | Feature complete MVP | Push, creator flow, lezárás és díjak |
| M6 | H16 vége | Store-ready | Jogi anyagok, store-anyagok, biztonsági és terheléses teszt kész |
| M7 | H18 | **Publikus kiadás** | App Store + Google Play |

| Hét | Fázis | Sprint | Gép | Mérföldkő |
|---|---|---|---|---|
| H1 | A – Alap | Stabil alap és biztonsági háló | Windows | M0 |
| H2 | A – Alap | Döntések és API-szerződés | Windows + telefonok | M1 |
| H3 | A – Alap | Backend helyesség a szerződés szerint | Windows | – |
| H4 | B – Első kattintható app | Mobil skeleton I – első kattintható app | Windows + telefonok | M2 |
| H5 | B – Első kattintható app | Mobil skeleton II | Windows + telefonok | – |
| H6 | C – Egyszerűsítés, auth, staging | Backend egyszerűsítés | Windows | – |
| H7 | C – Egyszerűsítés, auth, staging | Valódi auth | Windows + telefonok | – |
| H8 | C – Egyszerűsítés, auth, staging | Staging, CI/CD, első belső build | Windows | M3 |
| H9 | D – Health integráció | Mac-átállás és HealthKit | Mac | – |
| H10 | D – Health integráció | Health Connect és platformsemleges modell | Mac | – |
| H11 | D – Health integráció | Méltányosság és csalás elleni alapok | Mac | M4 |
| H12 | E – Engagement | Push és értesítések | Mac | – |
| H13 | E – Engagement | Creator flow, lezárás, díjak | Mac | M5 |
| H14 | F – Kiadás | GDPR és jogi alapok | Mac | – |
| H15 | F – Kiadás | Polish és minőség | Mac | – |
| H16 | F – Kiadás | Store-anyagok és kiadás előtti ellenőrzések | Mac | M6 |
| H17 | F – Kiadás | Béta | Mac | – |
| H18 | F – Kiadás | Kiadás | Mac | M7 |

**Fázisok:** A = Alap (H1–H3) · B = Első kattintható app (H4–H5) · C = Egyszerűsítés, auth, staging (H6–H8) · D = Health integráció (H9–H11) · E = Engagement (H12–H13) · F = Kiadás (H14–H18) · P = Puffer (H19–H20)

---

## 7. Sprintek

### H1 · Stabil alap és biztonsági háló

**Fázis:** A – Alap · **Gép:** Windows · **Mérföldkő:** M0 · **Findingek:** OPS-07, TEST-04, TEST-01, TEST-02, SEC-01, SEC-02, SEC-03, SEC-10, OPS-02, DOC-01

**Cél:** A projekt tiszta gépen elinduljon, a tesztek zöldek legyenek, a CI valódi kapu legyen, és a reprodukált biztonsági rések záródjanak.

- **N1 – Indítható dev stack (minimális javítás).** Pinelt image-tagek (konkrét `postgres:18.x`, konkrét LocalStack-verzió); explicit `PGDATA=/var/lib/postgresql/data` (a másik gépen lévő meglévő adat miatt ez a biztonságos változat); `curl` nélküli healthcheck; `.gitattributes` (`*.sh`, `*.go` → `eol=lf`) + `git add --renormalize`. A LocalStackbe ezen túl nem fektetünk, a H6-ban kikerül. *Teszt:* `docker compose down -v` majd `up` üres volume-okkal; a verifier lefut.
- **N2 – Zöld tesztek.** A dátum-bomba javítása (relatív dátumok); integrációs tesztek saját fixture-rel (user → challenge, FK); a `UserRepo` `ErrNotFound`-szerződésének követése; SQS-teszt: saját queue + `require.Len` (az okot max. 1 órás időkerettel vizsgáld, mert a queue a H6-ban úgyis megszűnik); `gofmt` a 7 fájlon. *Teszt:* `go test ./...` zöld DB-vel és DB nélkül is.
- **N3 – Tesztinfrastruktúra + CI-kapuk.** `testcontainers-go` (Postgres) a repo-tesztekhez, hogy a CI-ben is fussanak; `httptest`-alapú handler-teszt segédfüggvények; CI: gofmt-ellenőrzés, `go vet`, `golangci-lint` (alap szabálykészlet), `go test -race` (Linux runneren van cgo), `govulncheck`; trigger: PR + main. *Teszt:* Egy próba-PR-on minden kapu lefut és zöld.
- **N4 – Fail-closed config és dev-auth.** `LoadConfig() (*Config, error)`; `APP_ENV` whitelist (development/test/staging/production); legalább 32 byte-os `JWT_SECRET` kötelező nem-dev környezetben; TTL-ek configból; `register-dev` csak `ENABLE_DEV_AUTH=true` mellett, **participant** szereppel; a compose adja át az `APP_ENV`-et és az `S3_PUBLIC_URL`-t; a `.env.example` a kanonikus kulcslista, a Build Config sablon archiválva. *Teszt:* Táblázatos config-unit tesztek; handler-teszt: flag nélkül a dev-auth 404; a token szerepe participant.
- **N5 – Rate limit, middleware-ek, hét zárása.** Az `X-Verifier-ID` ág törlése; `SetTrustedProxies`; `Recovery` legyen az első middleware; elutasított kérés ne számítson bele a limitbe; `X-Request-ID` csak UUID lehet. README: helyi indítás leírása. **Kapuk:** G1 (Android emulátor Windows ARM64-en?), és fut-e egy hello-world Expo Go-ban mindkét telefonon. *Teszt:* Regressziós handler-tesztek a SEC-03 reprodukciójára (header-rotálás, XFF-hamisítás → 429). Hét zárása: CI és verifier zöld.

**Tesztek a héten:** Minden javított finding kap regressziós tesztet. A CI-kapuk innentől kötelezők.  
**Kész, ha (DoD):** Friss klónból `make up` + `make test` zöld; a SEC-01/02/03 élő reprodukciói nem működnek, és tesztek őrzik őket.

### H2 · Döntések és API-szerződés

**Fázis:** A – Alap · **Gép:** Windows + telefonok · **Mérföldkő:** M1 · **Findingek:** PLAN-01, ARCH-07, BUG-03, DOC-02

**Cél:** A mobil stack, a hosting és az auth eldöntése mérhető kritériumokkal, és az API-szerződés befagyasztása az első UI-kód előtt.

- **N1 – Mobil spike I (Expo).** Android dev build (EAS, nem kell hozzá Apple-fiók) fizikai eszközre; Health Connect: napi lépés, aktív energia, aktív perc aggregátum, forrás- és kézi bevitel szerinti szűrés. iOS/HealthKit: dokumentáció alapján, illetve ha az Apple Developer tagság már él, EAS dev builddel iPhone-on. *Teszt:* Spike-jegyzőkönyv: mi működött, melyik eszközön, milyen adattal.
- **N2 – Mobil spike II és döntés (ADR-0001).** Ugyanaz a kérdéssor Flutterre (`health` package): dokumentáció, és rövid próba, ha az Expo elbukik. ADR-0001 kritériumai: health-képességek mindkét platformon, Mac-igény (G2), build/OTA, TypeScript vs. Dart. Alapértelmezés: Expo, ha a health modulok megfelelnek. *Teszt:* ADR-0001 elfogadva, kapu G2 lezárva.
- **N3 – Infra-döntések, fiókok.** ADR-0002: queue (River). ADR-0003: fájltárolás (MinIO dev, S3-kompatibilis EU prod). ADR-0004: hosting (EU PaaS + managed Postgres PITR-rel; régió, ár, backup összevetése, *ellenőrizendő*). ADR-0005: auth (saját JWT + Apple/Google ID token + DB session). Fiókok indítása: Apple Developer Program, Google Play Console, Expo. *Teszt:* ADR-ek a repóban (`docs/adr/`).
- **N4 – OpenAPI v0: a szerződés befagyasztása.** `log_date` = `YYYY-MM-DD` + a user IANA timezone-ja (a profilban); naplózható: ma és tegnap, helyi idő szerint; ranglista-elem: `display_name` + `avatar_url`; kurzor-lapozás (lista, ranglista); hibakód-katalógus (code ↔ HTTP státusz); draft-láthatóság. Spec-first `api/openapi.yaml`; Go: `oapi-codegen` (típusok, opcionálisan strict Gin server); TS: `openapi-typescript` + `openapi-fetch`. *Teszt:* OpenAPI-lint (pl. Redocly vagy Spectral) a CI-ben.
- **N5 – Repo-rendezés, hét zárása.** A régi `.docs/Dev Plan` archiválása (`.docs/archive/`); `.github/skills` kiköltöztetése (opcionális, DOC-02); monorepo-szerkezet: `/backend`, `/mobile`, `/api`, `/docs`. Szerződés-review: van-e minden, ami a H4–H5 képernyőihez kell? *Teszt:* CI zöld; a spec lintelve.

**Tesztek a héten:** Spike-eredmények jegyzőkönyvben; OpenAPI-lint zöld.  
**Kész, ha (DoD):** ADR-0001…0005 elfogadva; az OpenAPI v0 befagyasztva; a fiókigénylések elindítva.

### H3 · Backend helyesség a szerződés szerint

**Fázis:** A – Alap · **Gép:** Windows · **Findingek:** BUG-01, BUG-02, BUG-03, BUG-04, BUG-05, BUG-06, BUG-07, BUG-09, BUG-10, BUG-11, BUG-14, SEC-07, SEC-08, ARCH-01, ARCH-03, ARCH-07, TEST-02

**Cél:** Minden olyan backend-hiba javítása, ami a klienst vagy az adatot érinti, hogy a UI már helyes API-ra épüljön.

- **N1 – Leaderboard → Postgres.** A Redis ZSET és a rebuild-parancs törlése; index `(challenge_id, current_score DESC, user_id)`; rang window functionnel; `display_name` + `avatar_url` a válaszban; kurzor-lapozás. A napi Redis-lock törlése (DB UNIQUE, a `23505` → 409). *Teszt:* Integrációs teszt a BUG-01 forgatókönyvére: 3 user, 1 kilép → 2 marad a listán, helyes rangokkal.
- **N2 – Napló: dátum, 0 értékek, tranzakció.** `YYYY-MM-DD` + a user timezone-ja, ma/tegnap szabály (BUG-03, BUG-09); 0 értékek elfogadása (BUG-02); napló-insert + `current_score = current_score + $s` egy tranzakcióban (BUG-05); egységes NUMERIC score migrációval (BUG-06); a streak a mai/tegnapi naptól számol (BUG-10). *Teszt:* Táblázatos időzóna-tesztek (Budapest 00:30, DST-váltás napja); handler-teszt a 0 értékre.
- **N3 – Hibák, authz, láthatóság.** Tipizált domain-hibák + egyetlen `mapError` (404/403/409/422; 5xx-nél generikus üzenet) (BUG-11, SEC-07); `authorizeChallengeOwner` (ARCH-03); a cover uploadnál célzott `UPDATE` (BUG-04); draft-szűrés (SEC-08). *Teszt:* Handler-tesztek minden hibakódra az OpenAPI-katalógus szerint.
- **N4 – OpenAPI-megfelelés, seed.** A válaszok validálása a spec ellen a handler-tesztekben (pl. `kin-openapi`); lapozás végig; a seed frissítése a mobilfejlesztéshez (több challenge-státusz, nevek, avatarok). *Teszt:* Minden fő endpointra van spec-validált teszt.
- **N5 – Telefonos elérés, hét zárása.** Az API base URL és az `S3_PUBLIC_URL` LAN IP-re (vagy tunnelre) állítva; a dev-auth flag mögött; smoke a telefon böngészőjéből (`/healthz`). *Teszt:* Teljes regresszió; az audit élő reprodukcióinak megismétlése, és mind negatív.

**Tesztek a héten:** A SEC-01/03, BUG-01/02/03 reprodukciók automatizált regressziós tesztként léteznek és zöldek.  
**Kész, ha (DoD):** A backend megfelel az OpenAPI v0-nak; a telefon eléri a fejlesztői gépet.

### H4 · Mobil skeleton I – első kattintható app

**Fázis:** B – Első kattintható app · **Gép:** Windows + telefonok · **Mérföldkő:** M2 · **Findingek:** PLAN-01

**Cél:** A hét végén mindkét telefonon végig lehessen kattintani a fő flow-t a lokális backenddel.

- **N1 – Expo-projekt.** TypeScript strict, Expo Router, ESLint/Prettier, TanStack Query, generált API-kliens, környezeti beállítások (API base URL), `expo-secure-store`. CI: typecheck + lint + Jest. *Teszt:* A CI mobil-jobja zöld.
- **N2 – Dev-login és app-váz.** Dev-login képernyő (flag mögött); token-tárolás; refresh-kezelés; tab-navigáció (Challenge-ek, Saját, Profil). *Teszt:* Jest: auth-állapotkezelés.
- **N3 – Challenge-lista és részletek.** Kurzor-lapozás, pull-to-refresh; egységes loading/empty/error komponensek. *Teszt:* Komponenstesztek az állapotokra.
- **N4 – Join/leave és kézi napló.** Napi napló-űrlap (lépés, kalória, aktív perc; 0 megengedett; dátum: ma/tegnap); a szerver hibakódjainak megjelenítése. *Teszt:* Jest + RNTL: űrlap-validáció, API-hibák megjelenítése.
- **N5 – Kattintgatás telefonon (M2).** Expo Go (vagy dev build) iOS-en és Androidon a lokális backenddel; hibák felvétele a backlogba. *Teszt:* Manuális smoke-lista mindkét telefonon.

**Tesztek a héten:** Jest + RNTL az űrlapokra és az állapotokra; manuális smoke-lista.  
**Kész, ha (DoD):** Mindkét telefonon: login → lista → részletek → join → napló.

### H5 · Mobil skeleton II

**Fázis:** B – Első kattintható app · **Gép:** Windows + telefonok · **Findingek:** TEST-02

**Cél:** A skeleton teljessé tétele (ranglista, haladás, profil), E2E-teszttel és i18n-alapokkal.

- **N1 – Ranglista és haladás.** Ranglista (név, avatar, saját pozíció kiemelve, lapozás); my-progress (score, streak). *Teszt:* Komponenstesztek.
- **N2 – Profil.** Megjelenítési név, timezone a készülékből, avatar a meglévő endpointtal (H6-ban presignedre vált). *Teszt:* Jest.
- **N3 – Maestro E2E alap.** Flow: login → join → napló → ranglista Androidon (iOS-en a Maestro Macet igényel, *ellenőrizendő*). *Teszt:* A Maestro flow lokálisan zöld.
- **N4 – i18n és akadálymentesség alapjai.** hu/en (`i18next` + `expo-localization`); dátum- és számformázás helyi idő szerint; akadálymentességi címkék, kontraszt, dinamikus betűméret. *Teszt:* Manuális ellenőrzés nagy betűmérettel.
- **N5 – Bug bash, hét zárása.** Végigkattintás mindkét telefonon; UX-jegyzetek; döntés: kell-e szerződésmódosítás (ha igen: OpenAPI v0.1, tudatosan). *Teszt:* Regresszió: Go-tesztek + Jest + Maestro.

**Tesztek a héten:** A fő flow E2E-lefedettsége Androidon.  
**Kész, ha (DoD):** Minden képernyőnek van loading/empty/error állapota; a fő flow E2E-teszttel védett.

### H6 · Backend egyszerűsítés

**Fázis:** C – Egyszerűsítés, auth, staging · **Gép:** Windows · **Findingek:** ARCH-01, ARCH-02, ARCH-04, ARCH-06, BUG-08, BUG-12, BUG-13, SEC-03, SEC-05, SEC-06, SEC-09, OPS-04, OPS-06, TEST-03, DOC-01

**Cél:** Licencfüggés nélküli, 3 konténeres dev stack, tranzakcionális háttérmunka, és Go E2E a bash verifier helyett.

- **N1 – River.** River-migráció; a worker ugyanabból a kódbázisból fut; első job: `challenge_published` fan-out idempotensen (ARCH-04); tranzakcionális enqueue (ARCH-01); az SQS-kliens törlése. *Teszt:* Integrációs teszt: rollback esetén nem jön létre job.
- **N2 – MinIO és presigned upload.** MinIO a dev compose-ban; presigned PUT (avatar, cover); méret- és content-type ellenőrzés véglegesítéskor; a régi objektum törlése (SEC-05); `BaseEndpoint` a deprecated resolver helyett (OPS-06). Mobil: az avatar presigned flow-ra vált. *Teszt:* testcontainers MinIO-val; Jest a feltöltési flow-ra.
- **N3 – goose, séma-keményítés, életciklus-alap.** goose (embed, lock, explicit irány) (BUG-13); migráció: NOT NULL/CHECK, `end_date > start_date`, kompozit indexek, `rows.Err()` mindenhol (BUG-12); a státusz a dátumokból jön + periodikus River-job (BUG-08 alap). Ahol hozzányúlsz, ott kis interfészek és unit-of-work (ARCH-02), big-bang refaktor nélkül. *Teszt:* Migrációs teszt friss DB-n (up, down, up).
- **N4 – Compose karcsúsítás.** Kikerül: LocalStack, Redis, WS service, nginx (SEC-09, OPS-04). Rate limit in-process, autentikált route-on per-user (SEC-03 vége). Dead code törlése (ARCH-06). Az e-mail (SES) kivezetése; PII nem megy jobba vagy logba (SEC-06). Dev stack: postgres + minio + api. *Teszt:* Friss klón: `make up` → `make test` zöld.
- **N5 – Go E2E a bash verifier helyett.** A fő flow `httptest` + testcontainers (Postgres + MinIO) alapon; a `verify_infra.sh` archiválva vagy rövid smoke-ra szűkítve (TEST-03); README frissítése. *Teszt:* A Go E2E a CI-ben fut.

**Tesztek a héten:** Go E2E a CI-ben; River- és MinIO-integrációs tesztek.  
**Kész, ha (DoD):** 3 konténeres dev stack licencfüggés nélkül; minden háttérmunka tranzakcionálisan kerül sorba.

### H7 · Valódi auth

**Fázis:** C – Egyszerűsítés, auth, staging · **Gép:** Windows + telefonok · **Findingek:** SEC-04, BUG-15

**Cél:** Apple- és Google-login, visszavonható sessionök, fióktörlés: a store-ok alapkövetelményei.

- **N1 – Séma.** `auth_identities(provider, subject)`; nullable e-mail, részleges unique index (`WHERE deleted_at IS NULL`); `sessions` tábla (hash-elt opaque refresh token, eszköz, lejárat, `revoked_at`). *Teszt:* Migrációs és repo-tesztek.
- **N2 – ID-token ellenőrzés.** Apple és Google ID token: JWKS, `iss`/`aud`/`exp`/nonce; a user-összekapcsolás szabályai; az access JWT kap `iss`/`aud` claimet. *Teszt:* Unit tesztek hamis és lejárt tokenekre.
- **N3 – Refresh-forgatás.** Forgatás + újrahasználat-detektálás (a token-család visszavonása); logout; „kijelentkezés minden eszközről”. *Teszt:* Visszajátszásos tesztek.
- **N4 – Mobil login.** Sign in with Apple (`expo-apple-authentication`), Google Sign-In; tokenek secure store-ban; a dev-login csak dev buildben. iOS-en dev build kell (Expo Go nem elég), ehhez Apple Developer tagság. Ha még nincs: Androidon tesztelj, az iOS a H8-ba csúszik. *Teszt:* Manuális login-teszt mindkét platformon.
- **N5 – Fióktörlés, hét zárása.** Fióktörlés az appban és webes URL-en (store-követelmény), adattörlés/anonimizálás; auth-ellenőrzőlista (az OWASP ASVS releváns pontjai). *Teszt:* Integrációs teszt: törlés után nincs belépés, a ranglistán anonimizált.

**Tesztek a héten:** Token- és session-tesztek; manuális login mindkét platformon.  
**Kész, ha (DoD):** Valódi loginnal be lehet lépni dev buildből; a refresh forog és visszavonható; van fióktörlés.

### H8 · Staging, CI/CD, első belső build

**Fázis:** C – Egyszerűsítés, auth, staging · **Gép:** Windows · **Mérföldkő:** M3 · **Findingek:** OPS-01, OPS-03, OPS-05

**Cél:** A staging publikus HTTPS-en fut, és az app store-teszt csatornán keresztül a saját telefonodon van.

- **N1 – Prod image és config.** Multi-stage, statikus/distroless, nem root; DSN/TLS configból (`sslmode=verify-full`), jelszó-escape; EU régió (OPS-03). *Teszt:* Az image lokálisan elindul prod-szerű configgal.
- **N2 – Staging-környezet.** EU PaaS + managed Postgres (PITR backup) + EU objektumtár; secrets a platform secret-store-jában; HTTPS; a migráció deploy-lépés. *Teszt:* Smoke a stagingen.
- **N3 – CI/CD és megfigyelhetőség.** main → staging deploy; verziózás; dokumentált rollback; Sentry (backend + mobil, PII-szűréssel); alap metrikák/health; mindenhol `slog` (OPS-05). *Teszt:* Szándékos hiba → megjelenik a Sentryben.
- **N4 – EAS és store-csatornák.** Build-profilok (development/preview/production), bundle ID-k, placeholder ikon; első TestFlight internal és Play internal build a stagingre mutatva. *Teszt:* Telepítés a store-csatornáról mindkét telefonra.
- **N5 – Adatvédelem v0, tesztelők, hét zárása.** Adatvédelmi tájékoztató v0 publikus URL-en; tesztelők toborzása a Play closed testhez; **kapu G3: Mac-beszerzés**. *Teszt:* Smoke a store-build + staging párosra.

**Tesztek a héten:** Staging-smoke, Sentry-próba, store-build telepítése.  
**Kész, ha (DoD):** A main automatikusan stagingre deployol; mindkét platformon van telepíthető belső build.

### H9 · Mac-átállás és HealthKit

**Fázis:** D – Health integráció · **Gép:** Mac · **Findingek:** OPS-07

**Cél:** A Mac legyen a fő gép, és az iOS health-adat szinkronja működjön.

- **N1 – Mac-átállás (fél nap) + HealthKit-előkészítés.** A 4. fejezet checklistje: ez egyben az OPS-07 végső „friss gépes” próbája. Utána HealthKit entitlement és usage stringek. *Teszt:* Friss gépen `make up` + `make test` zöld.
- **N2 – HealthKit-olvasás.** Jogosultság-flow; lépés, aktív energia és edzésperc napi aggregátumai. *Teszt:* Unit tesztek az aggregálásra.
- **N3 – Forrásszűrés.** `wasUserEntered`, forrás-app; platformsemleges payload összeállítása. *Teszt:* Unit tesztek a szűrésre.
- **N4 – Szinkron.** Ma/tegnap automatikus beküldése app-megnyitáskor; idempotens upsert a backend felé; a háttérfrissítés lehetőségeinek felmérése (*ellenőrizendő*). *Teszt:* Integrációs teszt az idempotenciára.
- **N5 – Eszközteszt, hét zárása.** Teszt valódi iPhone-on (a simulator health-adata korlátozott, *ellenőrizendő*); Maestro iOS-flow beállítása. *Teszt:* Regresszió, staging-build.

**Tesztek a héten:** Unit tesztek az aggregálásra és szűrésre; eszközteszt.  
**Kész, ha (DoD):** Az iOS-es health-szinkron valódi eszközön működik.

### H10 · Health Connect és platformsemleges modell

**Fázis:** D – Health integráció · **Gép:** Mac · **Findingek:** ARCH-05

**Cél:** Az Android health-szinkron, és a backend forrásmodelljének platformfüggetlenné tétele.

- **N1 – Platformsemleges forrásmodell.** Backend: `platform`, `source_app`, `was_user_entered`; migráció a HealthKit-specifikus mezőkről. *Teszt:* Migrációs és API-tesztek.
- **N2 – Health Connect-olvasás.** Jogosultságok; lépés, aktív kalória, edzésperc. A „total vs. active calories” eltérés ellenőrzése. *Teszt:* Unit tesztek.
- **N3 – Közös szinkronmodul.** Ugyanaz a logika mindkét platformon; hibakezelés (visszavont jogosultság, nincs adat). *Teszt:* Jest a közös modulra.
- **N4 – Health Connect-deklaráció beadása.** Play Console-deklaráció most, mert az átfutás hosszú lehet (*ellenőrizendő*).
- **N5 – Eszközteszt, hét zárása.** Fizikai Android eszköz; Maestro-flow a jogosultság nélküli ágra. *Teszt:* Regresszió.

**Tesztek a héten:** Közös szinkronmodul tesztjei; eszköztesztek.  
**Kész, ha (DoD):** Mindkét platformon szinkronizál; a backend modellje platformsemleges.

### H11 · Méltányosság és csalás elleni alapok

**Fázis:** D – Health integráció · **Gép:** Mac · **Mérföldkő:** M4 · **Findingek:** ARCH-05

**Cél:** A verseny legyen méltányos és nehezen csalható, és működjön több eszközön.

- **N1 – Scoring v2.** A challenge Type/Goal mezője alapján; verziózott scoring; fixture-tesztek. *Teszt:* Determinisztikus fixture-tesztek.
- **N2 – Plauzibilitás.** Napi felső korlátok; a kézi bevitel jelölése vagy súlyozása; gyanús ugrások jelzése; egyszerű admin-lista a moderáláshoz. *Teszt:* Unit és API-tesztek a szabályokra.
- **N3 – Eszközmátrix.** Legalább 1 iPhone (aktuális iOS) és 1–2 Android (különböző Health Connect-verziók); a talált hibák javítása. *Teszt:* Manuális mátrix-jegyzőkönyv.
- **N4 – Teljesítmény és hálózat.** Hidegindítás, lista-görgetés, repülőgép mód (TanStack Query cache és perzisztencia). *Teszt:* Mért indulási idő; offline-forgatókönyvek.
- **N5 – Hét zárása (M4).** E2E regresszió, staging-deploy, belső store-buildek. *Teszt:* Teljes regresszió.

**Tesztek a héten:** Scoring-fixture-ök, plauzibilitási tesztek, eszközmátrix.  
**Kész, ha (DoD):** Health mindkét platformon, méltányos scoringgal és alap csalásvédelemmel.

### H12 · Push és értesítések

**Fázis:** E – Engagement · **Gép:** Mac

**Cél:** Az app magától hozza vissza a usert (emlékeztető, helyezésváltozás), és elindulnak a külső béta-órák.

- **N1 – Push-alapok.** Token-regisztráció (`expo-notifications`), backend `devices` tábla, APNs-kulcs és FCM beállítása (EAS credentials). *Teszt:* Push valódi eszközre.
- **N2 – Értesítési jobok.** River-jobok: challenge publikálva, napi emlékeztető (helyi idő szerint), helyezésváltozás (throttlinggal). *Teszt:* Job-integrációs tesztek.
- **N3 – Beállítások és lista.** Opt-in/opt-out típusonként; egyszerű értesítési lista az appban. *Teszt:* Jest.
- **N4 – Külső tesztcsatornák indítása.** Play closed testing a toborzott tesztelőkkel (a kötelező időtartam innen számít, *ellenőrizendő*); TestFlight external: Beta App Review beadása.
- **N5 – Eszközteszt, hét zárása.** Push mindkét platformon (szimulátoron korlátozott). *Teszt:* Regresszió.

**Tesztek a héten:** Job-tesztek; push valódi eszközökön.  
**Kész, ha (DoD):** A push működik mindkét platformon; a closed testing és a Beta App Review elindult.

### H13 · Creator flow, lezárás, díjak

**Fázis:** E – Engagement · **Gép:** Mac · **Mérföldkő:** M5 · **Findingek:** BUG-08

**Cél:** A termék magja: challenge-ek létrehozása, lezárása és díjazása.

- **N1 – Létrehozás és szerkesztés.** Dátumok helyi időben, típus, cél, max. létszám; draft → publish. *Teszt:* Jest + API-tesztek.
- **N2 – Cover és díjak.** Cover presigned feltöltéssel; díjak kezelése (hozzáadás, módosítás, törlés). *Teszt:* E2E a creator flow-ra.
- **N3 – Lezárás (finalize).** Végeredmény-snapshot, holtverseny-szabály, nyertesek, díj-értesítés (BUG-08 teljes). *Teszt:* Integrációs tesztek a lezárásra, holtversennyel.
- **N4 – Eredményképernyő.** Eredmények, korábbi challenge-ek. *Teszt:* Komponenstesztek.
- **N5 – Feature freeze (M5).** E2E bővítése, staging-regresszió, backlog rendezése. *Teszt:* Teljes regresszió.

**Tesztek a héten:** Lezárási tesztek holtversennyel; creator E2E.  
**Kész, ha (DoD):** Feature complete MVP.

### H14 · GDPR és jogi alapok

**Fázis:** F – Kiadás · **Gép:** Mac

**Cél:** Az egészségadat jogszerű kezelése és a verseny jogi kerete (az audit 10. fejezete alapján).

- **N1 – Hozzájárulás.** Kifejezett, visszavonható hozzájárulás az egészségadatokhoz, külön képernyőn; adattakarékosság (csak napi aggregátum). *Teszt:* E2E: hozzájárulás nélkül nincs szinkron.
- **N2 – Adatexport és -törlés.** Az appban és weben; megőrzési idők; PII-mentes naplók. *Teszt:* Integrációs tesztek.
- **N3 – DPIA és szerződések.** DPIA-vázlat; adatfeldolgozók listája (hosting, Sentry, push); ÁSZF + verseny-szabályzat (díjak, „az Apple nem szponzor”); jogi átnézés kérése.
- **N4 – Ranglista-adatvédelem.** Becenév, opcionális avatar, korhatár és kiskorúak kezelése. *Teszt:* API-tesztek.
- **N5 – Jogi szövegek beépítése.** Adatvédelmi tájékoztató v1 az appban és a store-felületeken. *Teszt:* Manuális ellenőrzés.

**Tesztek a héten:** Hozzájárulás- és törlés-tesztek.  
**Kész, ha (DoD):** A jogi anyagok kész, átnézésre leadva, és be vannak építve az appba.

### H15 · Polish és minőség

**Fázis:** F – Kiadás · **Gép:** Mac

**Cél:** Professzionális érzet: offline, akadálymentesség, lokalizáció, teljesítmény.

- **N1 – Offline viselkedés.** Olvasás cache-ből; napló-beküldés újrapróbálással. *Teszt:* Repülőgép-módos forgatókönyvek.
- **N2 – Akadálymentesség.** VoiceOver és TalkBack végigjárás; sötét mód; dinamikus betűméret. *Teszt:* Ellenőrzőlista.
- **N3 – Lokalizáció és időzóna-élek.** hu/en véglegesítése; DST-váltás és éjfél körüli esetek. *Teszt:* Táblázatos tesztek.
- **N4 – Teljesítmény és stabilitás.** Bundle-méret, képek; crash-mentesség a Sentry alapján. *Teszt:* Mérés.
- **N5 – Ikon, splash, onboarding.** A jogosultságkérések magyarázata az onboardingban. *Teszt:* Manuális.

**Tesztek a héten:** Offline-, akadálymentességi és időzóna-tesztek.  
**Kész, ha (DoD):** Nincs ismert kritikus UX-hiba; a crash-free arány a célérték felett.

### H16 · Store-anyagok és kiadás előtti ellenőrzések

**Fázis:** F – Kiadás · **Gép:** Mac · **Mérföldkő:** M6

**Cél:** Minden készen áll a beadásra, és a biztonsági és terheléses ellenőrzések lefutottak.

- **N1 – App Store-anyagok.** Adatvédelmi címkék, HealthKit-használati leírás, review notes **demófiókkal**, képernyőképek (simulatorból vagy eszközről).
- **N2 – Google Play-anyagok.** Data safety; a Health Connect-deklaráció állapota; tartalmi besorolás; célközönség.
- **N3 – Biztonsági átnézés.** OWASP MASVS-lite (mobil), API-ellenőrzőlista; `govulncheck`/`gosec`; secret-szkennelés; függőségfrissítés. *Teszt:* Jegyzőkönyv, javítások.
- **N4 – Terheléses teszt.** k6 a stagingen, a becsült csúcs 5-szörösével; indexek, lassú lekérdezések. *Teszt:* k6-riport.
- **N5 – Release-ellenőrzőlista (M6).** Verziók, build-számok, OTA-csatornák; rollback-terv.

**Tesztek a héten:** Biztonsági és terheléses teszt.  
**Kész, ha (DoD):** Store-ready.

### H17 · Béta

**Fázis:** F – Kiadás · **Gép:** Mac

**Cél:** Valódi felhasználók, valódi eszközök, napi triázs.

- **N1 – Production-környezet.** Külön DB és secrets; backup + **visszaállítási próba**. *Teszt:* Sikeres visszaállítás.
- **N2 – Külső béta I.** TestFlight external + Play closed; napi triázs. *Teszt:* Hibák javítása regressziós teszttel.
- **N3 – Külső béta II.** Visszajelzések feldolgozása, javítások. *Teszt:* Regresszió.
- **N4 – Külső béta III.** Stabilizálás; csak hibajavítás. *Teszt:* Regresszió.
- **N5 – Go/No-go.** Crash-free arány; 0 kritikus hiba; a Play closed testing feltétele teljesült. *Teszt:* Döntés dokumentálva.

**Tesztek a héten:** Béta-visszajelzésekből regressziós tesztek.  
**Kész, ha (DoD):** Go döntés.

### H18 · Kiadás

**Fázis:** F – Kiadás · **Gép:** Mac · **Mérföldkő:** M7

**Cél:** Az app élesben, mindkét store-ban.

- **N1 – Production deploy és beadás.** App Store review, Play production. *Teszt:* Smoke a productionön.
- **N2 – Review-válaszok I.** Esetleges elutasítás javítása (leggyakoribb kockázat: 5.1.1, 5.1.3, 5.3, 4.8, *ellenőrizendő*).
- **N3 – Review-válaszok II.** Újrabeadás, ha kell.
- **N4 – Megjelenés.** Monitorozás (Sentry, metrikák), ügyelet magadnak. *Teszt:* Riasztások működnek.
- **N5 – Retro és v1.1 backlog.** Élő ranglista, Redis vagy skálázás csak mért igény esetén, e-mail.

**Tesztek a héten:** Production-smoke, monitorozás.  
**Kész, ha (DoD):** Publikus kiadás.

### Puffer

H19–H20: puffer store-elutasításokra, a Health Connect-jóváhagyás csúszására, betegségre és az élet egyéb dolgaira. Ha nem kell, korábban jön a kiadás.

---

## 8. Tesztelési stratégia

A tesztelés nem külön fázis: minden sprintben benne van, a H1–H2-ben felépített infrastruktúrára építve.

| Szint | Eszköz | Mitől | Hol fut |
|---|---|---|---|
| Backend unit (scoring, időzóna, életciklus) | `go test`, táblázatos tesztek | H1 | CI minden PR-on |
| Backend integráció (repo, tx, River, MinIO) | `testcontainers-go` | H1 (Postgres), H6 (River, MinIO) | CI |
| API/handler, OpenAPI-validációval | `httptest` + `kin-openapi` | H1 / H3 | CI |
| Backend E2E (fő flow) | Go E2E (a bash verifier helyett) | H6 | CI |
| Biztonsági kapuk | `govulncheck`, `golangci-lint` (gosec szabályok), secret-szkennelés | H1 / H16 | CI |
| Mobil unit/komponens | Jest + React Native Testing Library | H4 | CI |
| Mobil E2E | Maestro (Android: Windows/Mac; iOS: csak Mac, *ellenőrizendő*) | H5 (Android), H9 (iOS) | Lokálisan, minden N5-ön |
| Eszközmátrix | Manuális jegyzőkönyv | H11, H17 | Valódi eszközök |
| Terheléses teszt | k6 | H16 | Staging |
| Béta | TestFlight external, Play closed | H12 / H17 | Valódi userek |

- **Szabály:** minden bugfix regressziós teszttel érkezik. Ami egyszer élőben reprodukálható volt, azt teszt őrzi.
- **Kötelező CI-kapuk (H1-től):** gofmt, vet, lint, `-race`, govulncheck, unit + integráció; H2-től OpenAPI-lint; H4-től mobil typecheck/lint/Jest; H6-tól Go E2E.
- **Dátum- és időtesztek:** Budapest 00:30, DST-váltás napjai, UTC körüli határok: a BUG-03 miatt ezek kötelezők.
- **Minden N5:** teljes regresszió + demó a saját telefonon + a terv frissítése.

---

## 9. Kockázatok

| Kockázat | Valószínűség | Kezelés |
|---|---|---|
| Az Expo health modulok nem elég érettek | Közepes | H2-es spike; Flutter tartalék ág (ADR-0001) |
| Store-elutasítás (health adat, verseny/díjak) | Közepes | Korai review notes és jogi szöveg; 2 hét puffer |
| A Health Connect-deklaráció jóváhagyása csúszik | Közepes | Beadás már a H10-ben |
| A Play closed testing időigénye | Magas, ha kötelező | Indítás a H12-ben, tesztelők toborzása a H8-ban |
| Egyedüli fejlesztő kiesése | Közepes | Puffer, dokumentált környezet (OPS-07), kis commitok |
| Scope creep (WS, Redis, e-mail) | Magas | Az „Utána” lista; csak mért igényre |
| A Mac késik | Alacsony–közepes | EAS + fizikai iPhone; lassabb debug |
| Költségek (fiókok, hosting, Mac) | Közepes | Ingyenes szintek a stagingen; az árak *ellenőrizendők* |
| Adatvédelmi incidens | Alacsony, nagy hatású | EU hosting, minimális adat, PII-szűrés a Sentryben, fail-closed config |

---

## 10. Nyomonkövethetőség: audit → sprint

Az audit mind a 49 megállapítása hozzá van rendelve egy sprinthez. Részletek: [`AUDIT.md`](AUDIT.md).

| Finding | Sprint | Hogyan |
|---|---|---|
| SEC-01 | H1 | register-dev flag mögé, participant szerep |
| SEC-02 | H1 | Fail-closed config, legalább 32 byte-os secret, TTL configból |
| SEC-03 | H1, H6 | Header-bypass és trusted proxies (H1), per-user limit (H6) |
| SEC-04 | H7 | DB session, forgatott refresh |
| SEC-05 | H6 | Presigned upload, méretlimit, content-type |
| SEC-06 | H6 | SES kivezetése, PII nem megy jobba vagy logba |
| SEC-07 | H3 | mapError, generikus 5xx |
| SEC-08 | H3 | Draft-szűrés, lapozás |
| SEC-09 | H6 | Redis, nginx, LocalStack kikerül; a halott `ports:` eltűnik |
| SEC-10 | H1 | `X-Request-ID` UUID-validálás |
| BUG-01 | H3 | Leaderboard Postgresre (a Redis kivezetése) |
| BUG-02 | H3 | 0 értékek elfogadása |
| BUG-03 | H2, H3 | Szerződés (H2), implementáció (H3) |
| BUG-04 | H3 | Célzott UPDATE |
| BUG-05 | H3 | Insert + score update egy tranzakcióban |
| BUG-06 | H3 | Egységes NUMERIC score |
| BUG-07 | H3 | A Redis-lock törlése, DB UNIQUE |
| BUG-08 | H6, H13 | Státusz a dátumokból (H6), lezárás és díjak (H13) |
| BUG-09 | H3 | Csak ma és tegnap |
| BUG-10 | H3 | Streak a mai/tegnapi naptól |
| BUG-11 | H3 | Tipizált hibák |
| BUG-12 | H6 | Séma-keményítés goose-szal |
| BUG-13 | H6 | goose |
| BUG-14 | H3 | Megszűnik a Redis-rebuilddel együtt |
| BUG-15 | H7 | `auth_identities`, nullable e-mail |
| ARCH-01 | H3, H6 | Egy igazságforrás (H3), tranzakcionális enqueue (H6) |
| ARCH-02 | H6 | Kis interfészek, unit-of-work: csak az érintett részeken |
| ARCH-03 | H3 | `authorizeChallengeOwner`, mapError, konstansok configba |
| ARCH-04 | H6 | Fan-out River-jobban |
| ARCH-05 | H10, H11 | Platformsemleges forrásmodell, Type/Goal-alapú scoring |
| ARCH-06 | H6 | Dead code törlése |
| ARCH-07 | H2, H3 | OpenAPI v0, lapozás, nevek a ranglistán |
| OPS-01 | H8 | Prod image, staging, CI/CD |
| OPS-02 | H1 | `.env.example` kanonikus, validáció, a sablon archiválva |
| OPS-03 | H8 | TLS-képes DSN, EU régió |
| OPS-04 | H6 | A LocalStack kivezetése |
| OPS-05 | H8 | Sentry, metrikák, slog |
| OPS-06 | H6 | `BaseEndpoint` |
| OPS-07 | H1, H9 | Pin, PGDATA, healthcheck, `.gitattributes` (H1); végső próba a Mac-átállásnál (H9) |
| TEST-01 | H1 | CI-kapuk |
| TEST-02 | H1, H3, H5 | testcontainers + httptest (H1), regressziók (H3), mobil tesztek (H5) |
| TEST-03 | H6 | Go E2E a bash helyett |
| TEST-04 | H1 | A piros tesztek javítása |
| DOC-01 | H1, H6 | README: helyi indítás |
| DOC-02 | H2 | A régi devplan archiválása, a skillek kiköltöztetése (opcionális) |
| PLAN-01 | H2, H4 | Mobil stack döntés, Android a skeletontól |
| PLAN-02 | ez a terv | Deploy (H8), push (H12), jog (H14), store (H16) |
| PLAN-03 | ez a terv | Tartományos becslés, puffer, kapuk |
| PLAN-04 | ez a terv | Nincs „backend kész” mérföldkő a staging (M3) előtt |

---

## 11. Hogyan használd a tervet

- **Hétfő:** a sprint napjainak átnézése, finomítása (H9-től kötelező).
- **Minden nap:** a nap végén a feladat a DoD szerint kész, vagy tudatosan átkerül a következő napra.
- **Péntek (N5):** regresszió, demó telefonon, a terv frissítése; a kapudöntések ADR-be kerülnek.
- A HTML-nézetben a napok kipipálhatók. Az állapot csak a böngésződben (localStorage) tárolódik.
- A sprintekhez tartozó finding-ID-k az `audit.html` megfelelő kártyájára mutatnak.
