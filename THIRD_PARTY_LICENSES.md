# Сторонние компоненты

## EPUBCheck 5.3.0

- Назначение: валидация EPUB 3.3 (кнопка «Проверить EPUB…»).
- Лицензия: BSD-3-Clause, © W3C / IDPF.
- Источник: https://github.com/w3c/epubcheck
- Поставляется только в full-сборке (`-tags epubcheck`), в каталоге
  `core/epubcheck/epubcheck-runtime.zip`: `epubcheck/epubcheck.jar`, `lib/`,
  `licenses/`, `LICENSE.txt`, `THIRD-PARTY.txt`.

## OpenJDK (jlink runtime)

- Назначение: JRE для запуска EPUBCheck в full-сборке.
- Лицензия: GPLv2 with Classpath Exception.
- Источник: https://openjdk.org (сборка Temurin/локальный JDK через `jlink`).
- Исходный код: https://github.com/openjdk/jdk
- JRE не изменяется, распространяется как отдельный исполняемый компонент рядом с
  jar-файлом EPUBCheck.

## Прочее

Зависимости Go и фронтенда перечислены в `go.mod` и `frontend/package.json`;
их лицензии — MIT/BSD/Apache-2.0 и совместимы с MIT-лицензией проекта.
