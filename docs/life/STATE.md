# Life · состояние координации

Обновляет только руководитель в своей рабочей копии. Для возобновления открой ту же папку и ветку. В дочерних ветках может быть старая версия этой страницы. Сверяй данные с Git и Orca.

**Этап** — первый запуск выполнен: спецификация и общие данные зафиксированы, Run и две Task созданы, два Orca worker запущены и ожидают работы. Python и Go разрабатываются параллельно.
**Следующий шаг** — ждать `worker_done` от Python и Go, отвечать на вопросы команды, затем проверить результаты по Git, провести приёмку и интеграцию.
**Обновлено** — 2027-01-02 (MSK, UTC+3).

| Поле | Подтверждённое значение |
|---|---|
| Ветка руководителя | `life/lead` (от `main` = `269b614`; `main` не изменялась) |
| Базовый SHA с общей спецификацией | `77bc79066d87f1d57b9231c0d842b9760b2c6f62` — SPEC v1.0, каталог, сценарии, эталоны, `run-life.cmd`, `.gitignore` (спецификация — `f0ac870def2944f3b48227e8fa152ce3e41b2e4a`) |
| Run ID и сессия координатора | `run_05cc84024e8e`; координатор — сессия Orca `a90f087c-5656-4ff8-b49d-eff94050b32c` |
| Последний проверенный этап | Первый запуск: `run-create` + две `task-create` + `worker-start` для Python и Go — оба `state: ready`. До запуска: «Статус», обновление инструкций по D02, SPEC v1.0 (D03) |
| Препятствия и вопросы | Orca-проект координатора — folder (`C:\orca`), поэтому `worker-start --worktree new-child` отклонён (`Folder projects cannot create orchestration worktrees`). Дочерние worktree через git также не создались (git не смог создать каталог в `.git/worktrees`); по правилу lead.md подготовлены отдельные копии-клоны от базового SHA `77bc790` (ветки `life/python`, `life/go`), зарегистрированы как folder-workspace в Orca, worker запущен в каждую через `--worktree id:<repoId>::<path>`. Оба worker подтверждены Orca как `ready`. Окружение: Python 3.14.6, Go 1.27.5, OpenCode2 + DeepSeek (`deepseek/deepseek-flash`) — готовы |

| Исполнитель | Task ID | Dispatch ID | Ветка и папка | Статус | SHA результата | Следующий шаг |
|---|---|---|---|---|---|---|
| Python | `task_579ea742dc69` | `ctx_9ab972320772` | ветка `life/python`, workspace `life-python` (отдельная копия от `77bc790`) | Запущен, `ready` (`opencode2`, `deepseek/deepseek-flash`) | — | Реализация в `apps/python/` и журнал; ждём `worker_done` |
| Go | `task_d1d8e7b1117d` | `ctx_5b31b777bb4e` | ветка `life/go`, workspace `life-go` (отдельная копия от `77bc790`) | Запущен, `ready` (`opencode2`, `deepseek/deepseek-flash`) | — | Реализация в `apps/go/` и журнал; ждём `worker_done` |

## История

- 2027-01-02 — решение владельца D02: реализация на Rust отменена, Rust Developer выведен из активной команды. Файлы `docs/life/roles/rust.md` и `docs/life/work/rust.md` перенесены в `docs/life/archive/`. Task/Dispatch ID по Rust не создавались, результат отсутствует.
- 2027-01-02 — принята SPEC v1.0 и D03; созданы `shared/catalog.json` (5 фигур, 31 вариант), 14 сценариев `shared/scenarios/`, эталоны `shared/expected/`, эталонная модель `shared/reference/life_ref.py`, корневой выбор языка `run-life.cmd`.
- 2027-01-02 — первый запуск: Run `run_05cc84024e8e`, Task `task_579ea742dc69` (Python) и `task_d1d8e7b1117d` (Go), Dispatch `ctx_9ab972320772` и `ctx_5b31b777bb4e`; оба worker `ready`.
- Rust (выведен из проекта, D02): Task ID —, Dispatch ID —, статус — «Не запускался, исключён».

## Итоги и возобновление

Подтверждённых результатов разработки пока нет. Проверено: SPEC и общие данные в `life/lead`; оба worker запущены и находятся в состоянии `ready` в Orca (Run `run_05cc84024e8e`). Рабочие ветки исполнителей — `life/python` и `life/go` в отдельных копиях-клонах (origin указывает на основной репозиторий), базовый SHA обеих — `77bc79066d87f1d57b9231c0d842b9760b2c6f62`. Незавершённые действия: ожидание `worker_done`; после отчётов — сверка коммитов, границ файлов, тестов и `--check` по всем сценариям, ручная проверка окон и выбор языка, интеграция в отдельной ветке руководителя, запись `docs/life/RESULTS.md`. При возобновлении: сверить `orca orchestration task-list --run run_05cc84024e8e`, `worker-show --dispatch <ID>` и ветки `life/python`, `life/go` в клонах; не запускать повторную пару без причины.
