# Life — Python (tkinter)

Самостоятельная оконная версия игры «Жизнь» Конвея для Windows 10.
Только стандартная библиотека Python 3.14: GUI на `tkinter` (Tk 8.6),
внешних зависимостей и сборки не требуется.

## Требования

- Windows 10.
- Python 3.14 с `tkinter` (в комплекте официального установщика):
  `C:\Python314\python.exe`.
- Папка `shared/` во время работы приложения не нужна: каталог фигур
  хранится рядом с `main.py` в `apps/python/catalog.json`.

## Запуск

Из корня репозитория:

```powershell
C:\Python314\python.exe apps\python\main.py
```

Или из любой папки:

```powershell
C:\Python314\python.exe C:\path\to\apps\python\main.py
```

Также можно использовать `python apps/python/main.py`, если `python` в PATH
указывает на Python 3.14, или общий выбор языка `run-life.cmd` (пункт 1).

Локальное виртуальное окружение (необязательно, зависимостей нет):

```powershell
C:\Python314\python.exe -m venv .venv
.venv\Scripts\python.exe apps\python\main.py
```

Виртуальное окружение не добавляется в Git.

## Управление

- Левая кнопка мыши — кисть 3×3 клетки; движение с зажатой кнопкой
  интерполирует штрих с шагом 2 px.
- Правая кнопка мыши — панорамирование мира с ограничениями камеры.
- Окно фиксированное 1024×768, заголовок `Life — Python`.

## Проверка без окна (`--check`)

```powershell
C:\Python314\python.exe apps\python\main.py --check shared\scenarios\firework_threshold.json --out "$env:TEMP\python-firework_threshold.json"
```

Результат — UTF-8 JSON, сравнимый по значению с
`shared/expected/firework_threshold.json`. Неизвестные аргументы дают
сообщение об ошибке и код возврата 2.

## Тесты

Стандартный `unittest`, без сторонних пакетов:

```powershell
C:\Python314\python.exe -m unittest discover -s apps\python\tests -v
```

Тесты проверяют все 14 сценариев из `shared/scenarios/` против эталонов
(копии лежат в `apps/python/tests/shared/`), запуск `--check` через CLI в
отрыве от папки `shared/`, а также логику ядра: правило B3/S23, распознавание
5 фигур, счётчики, возрасты, фейерверк на переходе к возрасту 101, кисть,
панорамирование и ограничения камеры.

## Сборка

Сборка не требуется: приложение запускается напрямую из исходников.
