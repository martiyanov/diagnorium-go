# Подпись релизов Diagnorium — регламент и чек-лист

Редакция 25.12.2026. Основа: [CODE_SIGNING_POLICY.md](../CODE_SIGNING_POLICY.md), [SignPath Foundation terms](https://signpath.org/terms.html), [Microsoft SmartScreen reputation](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/smartscreen-reputation).

## Статус на 25.12.2026

- 1.5.4 — **не подписана**, SHA-256 и страница проверки опубликованы.
- Заявка в **SignPath Foundation** отправлена 25.12.2026 («Form submitted»); ждём ответа. Сертификат, если заявку одобрят, будет выдан **SignPath Foundation**, а не Степану Мартьянову.
- GitHub Actions workflow `.github/workflows/windows-build.yml` добавлен и успешно проверен (run 51829376139, 1m29s): собирает GUI EXE и CLI EXE из публичного репозитория.
- Microsoft Store пропущен по решению владельца (25.12.2026).
- Платный OV-сертификат — отложенный fallback; EV не покупать (с 2024 не обходит SmartScreen).

## Главные правила

1. **Каждый публичный релиз — с подписью**, если SignPath одобрен. Не выпускать смешанные релизы (подписанный EXE и неподписанный ZIP и т.п.).
2. **Один publisher identity.** Подписывать только через SignPath Foundation; не менять сертификат без причины, иначе репутация не переносится. При смене сертификата — явно предупредить пользователей.
3. **Никаких приватных ключей в проекте.** Ключ создаётся и хранится в HSM SignPath; не скачивать, не коммитить, не передавать агенту/чату/секретарям. MFA обязательна для GitHub и SignPath.
4. **Подписывать только свои артефакты из публичного исходника.** Сборка — из тега публичного репозитория через GitHub Actions; не подписывать локально изменённый EXE, сторонние файлы, форки без ревью.
5. **Каждую заявку на подпись одобряет владелец вручную** после проверки commit SHA, workflow run, тестов и SHA-256. Никакого автоодобрения.
6. **После подписи файл не менять.** Любое изменение → пересборка и новая подпись.

## Чек-лист подписанного релиза

### До сборки

- [ ] Версия и release notes согласованы; в `README.md`, `README.en.md`, `llms.txt`, сайте и download-странице нет старой версии.
- [ ] Все изменения в `main`; тег `vX.Y.Z` будет указывать на проверенный commit.
- [ ] Тесты прошли: Node regressions, Go tests, PowerShell helpers; для новых изменений — по `AGENTS.md`.
- [ ] Обновлены `CODE_SIGNING_POLICY.md` (если менялись роли/процесс) и страница `/download/`.
- [ ] В публичном репозитории включены MFA и защита ветки; workflow требует ручной запуск (`workflow_dispatch`).

### Сборка и подпись

- [ ] Запустить **Windows build** в GitHub Actions из нужного тега/коммита; дождаться успеха.
- [ ] Скачать артефакты workflow; зафиксировать run id, commit SHA и SHA-256 **неподписанных** артефактов.
- [ ] Создать signing request в SignPath.io для этих артефактов (после одобрения заявки — по инструкции SignPath).
- [ ] Проверить и одобрить запрос вручную: совпадает commit, run, размеры и хэши; нет посторонних файлов.
- [ ] Дождаться подписанного артефакта из SignPath; скачать его.

### Проверка подписи

- [ ] На Windows: `Get-AuthenticodeSignature .\Diagnorium.exe` → `Status: Valid`; `SignerCertificate.Subject` содержит `SignPath Foundation`; есть timestamp.
- [ ] `Get-AuthenticodeSignature` для CLI и (если подписывается) установщика/ZIP-содержимого.
- [ ] Сравнить SHA-256 подписанных файлов: они **отличаются** от неподписанных — это нормально; зафиксировать новые.
- [ ] Проверить, что подпись не нарушена после упаковки ZIP; не пересобирать ZIP с изменёнными файлами.

### Публикация

- [ ] Обновить `landing/diagnorium/download/` (EXE, ZIP, CLI, `SHA256SUMS.txt`) **и** `download/index.html` + `en/download/index.html`: новые SHA-256, дата, статус «подписано» (только после фактической проверки).
- [ ] Обновить `README.md`, `README.en.md`, GitHub Release notes: ссылка на SignPath Foundation, дата подписи, SHA-256, инструкция проверки.
- [ ] Приложить подписанные EXE/ZIP/CLI и `SHA256SUMS.txt` к GitHub Release; не заменять файлы задним числом.
- [ ] Задеплоить сайт; проверить `/download/`, `/en/download/`, ссылки и хэши; проверить, что старые ссылки на EXE не отдают 404.
- [ ] Записать в `docs/` дату, run id, commit, SHA-256, signer subject, результат `Get-AuthenticodeSignature`.
- [ ] Сообщить сообществу: подпись появилась; первые запуски всё равно могут предупреждать, пока репутация накапливается.

### После релиза

- [ ] Через несколько дней проверить, не изменился ли SignPath-статус/сертификат; следить за письмами SignPath.
- [ ] Не обещать «мгновенное исчезновение SmartScreen»: репутация накапливается на подписанных релизах с одним identity.
- [ ] При ложном срабатывании антивируса — отдельно: VirusTotal/Defender; не путать с репутацией издателя.

## Если SignPath откажет или не ответит

- Не подписывать «хоть чем-нибудь» и не понижать честность статуса.
- Fallback: OV через CA, который готов работать с вашей юрисдикцией/юрлицом; бюджет ~$150–300/год + HSM. Не EV.
- Для РФ Azure Artifact Signing недоступен; самоподписанный сертификат — только dev/Enterprise с управляемым доверием.
- Сохранять текущую страницу проверки, SHA-256, VirusTotal и честное предупреждение о SmartScreen; при отказе — вернуться к SignPath после роста репутации (публикации, отзывы, скачивания).

## Полезные ссылки

- [Code signing policy проекта](../CODE_SIGNING_POLICY.md)
- [Страница проверки скачанного файла](https://diagnorium.ru/download/)
- [SignPath Foundation conditions](https://signpath.org/terms.html)
- [Microsoft: code signing options](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/code-signing-options)
- [Microsoft: SmartScreen reputation](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/smartscreen-reputation)
- Исследование: [B71-CODESIGNING-SMARTSCREEN-2026-12-25.md](B71-CODESIGNING-SMARTSCREEN-2026-12-25.md)
