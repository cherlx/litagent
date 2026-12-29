import { expect, test } from "@playwright/test";
import { callsOf, getCalls, installMock, mockBook, mockLoadResult } from "./mock";

test("список: нумерация, сортировка по колонкам и сохранение направления", async ({ page }) => {
  const books = [
    mockBook("1", "Альфа", "Яков"),
    mockBook("2", "Бета", "Борис"),
    mockBook("3", "Гамма", "Анна"),
  ];
  await installMock(page, { books, view: "grid", sort: "title:asc" });
  await page.goto("/");

  await page.getByRole("button", { name: "Список", exact: true }).click();
  const rows = page.locator(".bl-row");
  const titles = page.locator(".bl-row .bl-title > div:first-child");
  const numbers = page.locator(".bl-row .bl-num");
  await expect(rows).toHaveCount(3);
  await expect(titles).toHaveText(["Альфа", "Бета", "Гамма"]);
  await expect(numbers).toHaveText(["1", "2", "3"]);

  await page.getByRole("button", { name: "Сортировать по колонке «Автор»" }).click();
  await expect(titles).toHaveText(["Гамма", "Бета", "Альфа"]);
  await expect(numbers).toHaveText(["1", "2", "3"]);

  await page.getByRole("button", { name: "Сортировать по колонке «Автор»" }).click();
  await expect(titles).toHaveText(["Альфа", "Бета", "Гамма"]);
  await expect(numbers).toHaveText(["1", "2", "3"]);

  const prefs = await callsOf(page, "LibrarySetPrefs");
  expect(prefs[0]).toEqual(["list", "title:asc"]);
  expect(prefs[prefs.length - 1]).toEqual(["list", "author:desc"]);
});

test("удаление: отмена диалога не вызывает бэкенд", async ({ page }) => {
  const book = mockBook("1", "Альфа", "Анна");
  await installMock(page, { books: [book], view: "list" });
  await page.goto("/");

  await page.getByRole("checkbox", { name: "Выбрать книгу Альфа" }).check();
  await page.locator(".select-bar").getByRole("button", { name: "Удалить", exact: true }).click();
  let dialog = page.getByRole("alertdialog", { name: "Удаление книг из библиотеки" });
  await expect(dialog).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);

  await page.locator(".select-bar").getByRole("button", { name: "Удалить", exact: true }).click();
  dialog = page.getByRole("alertdialog", { name: "Удаление книг из библиотеки" });
  await dialog.getByRole("button", { name: "Отмена" }).click();
  await expect(dialog).toHaveCount(0);

  await expect(page.locator(".bl-row")).toHaveCount(1);
  expect(await callsOf(page, "LibraryDelete")).toHaveLength(0);
});

test("удаление: «Удалить все» сразу удаляет выбранные книги во всех форматах", async ({ page }) => {
  const first = mockBook("1", "Альфа", "Анна", ["fb2", "epub"]);
  const second = mockBook("2", "Бета", "Борис");
  const third = mockBook("3", "Гамма", "Вера", ["fb2", "epub"]);
  await installMock(page, { books: [first, second, third], view: "list" });
  await page.goto("/");

  await page.getByRole("checkbox", { name: "Выбрать книгу Альфа" }).check();
  await page.getByRole("checkbox", { name: "Выбрать книгу Гамма" }).check();
  await page.locator(".select-bar").getByRole("button", { name: "Удалить все", exact: true }).click();

  await expect(page.getByRole("alertdialog")).toHaveCount(0);
  await expect(page.locator(".bl-row")).toHaveCount(1);
  await expect(page.locator(".bl-row .bl-title > div:first-child")).toHaveText(["Бета"]);
  await expect(page.getByText("Удалено книг: 2", { exact: true })).toBeVisible();
  await expect(page.locator(".select-bar")).toHaveCount(0);

  const calls = (await getCalls(page)).filter((c) => c.method === "LibraryDelete");
  expect(calls).toHaveLength(1);
  expect(calls[0].args).toEqual([[first.path, third.path]]);
});

test("удаление: «Удалить все» показывает частичную ошибку и перечитывает состояние", async ({ page }) => {
  const first = mockBook("1", "Альфа", "Анна");
  const second = mockBook("2", "Бета", "Борис");
  await installMock(page, {
    books: [first, second],
    view: "list",
    deleteResult: { deleted: 1, errors: ["«Бета»: файл занят"] },
  });
  await page.goto("/");

  await page.getByRole("checkbox", { name: "Выбрать книгу Альфа" }).check();
  await page.getByRole("checkbox", { name: "Выбрать книгу Бета" }).check();
  await page.locator(".select-bar").getByRole("button", { name: "Удалить все", exact: true }).click();

  await expect(page.getByRole("alertdialog")).toHaveCount(0);
  await expect(page.getByText("Удалено книг: 1, ошибок: 1. «Бета»: файл занят", { exact: true })).toBeVisible();
  await expect(page.locator(".bl-row")).toHaveCount(2);
  await expect(page.locator(".select-bar")).toBeVisible();

  const calls = await getCalls(page);
  const deleteIndex = calls.findIndex((c) => c.method === "LibraryDelete");
  expect(deleteIndex).toBeGreaterThanOrEqual(0);
  expect(calls.slice(deleteIndex + 1).some((c) => c.method === "LibraryState")).toBe(true);
});

test("удаление: частичная ошибка показывает счётчики и перечитывает состояние", async ({ page }) => {
  const first = mockBook("1", "Альфа", "Анна");
  const second = mockBook("2", "Бета", "Борис");
  await installMock(page, {
    books: [first, second],
    view: "list",
    deleteResult: { deleted: 1, errors: ["«Бета»: файл занят"] },
  });
  await page.goto("/");

  await page.getByRole("checkbox", { name: "Выбрать книгу Альфа" }).check();
  await page.getByRole("checkbox", { name: "Выбрать книгу Бета" }).check();
  await page.locator(".select-bar").getByRole("button", { name: "Удалить (2)" }).click();
  const dialog = page.getByRole("alertdialog", { name: "Удаление книг из библиотеки" });
  await dialog.getByRole("button", { name: "Удалить (2)" }).click();

  await expect(dialog).toHaveCount(0);
  await expect(page.getByText("Удалено книг: 1, ошибок: 1. «Бета»: файл занят", { exact: true })).toBeVisible();
  await expect(page.locator(".bl-row")).toHaveCount(2);

  const calls = await getCalls(page);
  const deleteIndex = calls.findIndex((c) => c.method === "LibraryDelete");
  expect(deleteIndex).toBeGreaterThanOrEqual(0);
  expect(calls.slice(deleteIndex + 1).some((c) => c.method === "LibraryState")).toBe(true);
});

test("удаление: «Все файлы книги» для нескольких выбранных книг", async ({ page }) => {
  const first = mockBook("1", "Альфа", "Анна");
  const second = mockBook("2", "Бета", "Борис");
  await installMock(page, { books: [first, second], view: "list" });
  await page.goto("/");

  await expect(page.locator(".bl-row")).toHaveCount(2);
  await page.getByRole("checkbox", { name: "Выбрать книгу Альфа" }).check();
  await page.getByRole("checkbox", { name: "Выбрать книгу Бета" }).check();
  await page.locator(".select-bar").getByRole("button", { name: "Удалить (2)" }).click();

  const dialog = page.getByRole("alertdialog", { name: "Удаление книг из библиотеки" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText("Альфа", { exact: true })).toBeVisible();
  await expect(dialog.getByText("Бета", { exact: true })).toBeVisible();
  await dialog.getByRole("button", { name: "Удалить (2)" }).click();

  await expect(dialog).toHaveCount(0);
  await expect(page.locator(".bl-row")).toHaveCount(0);
  await expect(page.getByText("Удалено книг: 2", { exact: true })).toBeVisible();

  const calls = (await getCalls(page)).filter((c) => c.method === "LibraryDelete");
  expect(calls).toHaveLength(1);
  expect(calls[0].args).toEqual([[first.path, second.path]]);
});

test("удаление: выбор FB2/EPUB, предпросмотр состава и удаление карточки без форматов", async ({ page }) => {
  const book = mockBook("1", "Книга в двух форматах", "Анна", ["fb2", "epub"]);
  await installMock(page, { books: [book], view: "list" });
  await page.goto("/");

  await page.getByRole("checkbox", { name: "Выбрать книгу Книга в двух форматах" }).check();
  await page.locator(".select-bar").getByRole("button", { name: "Удалить", exact: true }).click();
  let dialog = page.getByRole("alertdialog");
  await dialog.locator('input[name="delMode"]').nth(1).check();
  await expect(dialog.getByRole("button", { name: "Удалить файлы", exact: true })).toBeDisabled();
  await dialog.getByRole("checkbox", { name: /FB2/ }).check();
  await dialog.getByRole("button", { name: "Удалить файлы (FB2)" }).click();

  await expect(page.locator(".bl-row")).toHaveCount(1);
  await expect(page.locator(".bl-row .fmt-epub")).toBeVisible();
  await expect(page.locator(".bl-row .fmt-fb2")).toHaveCount(0);
  await expect(page.getByText("Удалено файлов: 1", { exact: true })).toBeVisible();

  let calls = (await getCalls(page)).filter((c) => c.method === "LibraryDeleteFiles");
  expect(calls).toHaveLength(1);
  expect(calls[0].args).toEqual([[book.path], ["fb2"]]);

  await page.locator(".select-bar").getByRole("button", { name: "Удалить", exact: true }).click();
  dialog = page.getByRole("alertdialog");
  await dialog.locator('input[name="delMode"]').nth(1).check();
  await expect(dialog.getByRole("checkbox", { name: /FB2/ })).toBeDisabled();
  await dialog.getByRole("checkbox", { name: /EPUB/ }).check();
  await dialog.getByRole("button", { name: "Удалить файлы (EPUB)" }).click();

  await expect(page.locator(".bl-row")).toHaveCount(0);
  await expect(page.getByText("Удалено файлов: 1, карточек удалено: 1", { exact: true })).toBeVisible();
  calls = (await getCalls(page)).filter((c) => c.method === "LibraryDeleteFiles");
  expect(calls).toHaveLength(2);
  expect(calls[1].args).toEqual([[book.path], ["epub"]]);
});

test("экспорт: изменённое название сохраняется до вызова Export", async ({ page }) => {
  const book = mockBook("1", "Старое название", "Анна", ["fb2", "epub"]);
  await installMock(page, {
    books: [book],
    view: "list",
    loadResult: mockLoadResult(book),
    metadata: {
      title: "Старое название",
      authors: "Анна Автор",
      translators: "",
      lang: "ru",
      seriesName: "",
      seriesNumber: "",
      publisher: "",
      date: "",
      isbn: "",
      annotation: "",
      keywords: "",
    },
    exportPath: "C:\\Library\\Новое название.epub",
  });
  await page.goto("/");

  await page.locator(".bl-row").first().click();
  await page.getByRole("button", { name: "Метаданные" }).click();
  const titleInput = page.locator(".meta-view input").first();
  await expect(titleInput).toHaveValue("Старое название");
  await titleInput.fill("Новое название");

  await page.getByRole("button", { name: "Собрать EPUB…" }).click();
  await expect(page.getByText("Сохранено: C:\\Library\\Новое название.epub", { exact: true })).toBeVisible();

  const calls = await getCalls(page);
  const exportIndex = calls.findIndex((c) => c.method === "Export");
  expect(exportIndex).toBeGreaterThan(0);
  const metaCalls = calls.slice(0, exportIndex).filter((c) => c.method === "SetMetadata");
  expect(metaCalls.length).toBeGreaterThan(0);
  expect(metaCalls[metaCalls.length - 1].args[0].title).toBe("Новое название");
});

test("правила и отчёт: экспорт отчёта и сброс профиля книги", async ({ page }) => {
  const book = mockBook("1", "Книга с профилем", "Анна", ["fb2", "epub"]);
  await installMock(page, {
    books: [book],
    view: "list",
    loadResult: mockLoadResult(book, { saved: true }),
    metadata: {
      title: "Книга с профилем",
      authors: "Анна Автор",
      translators: "",
      lang: "ru",
      seriesName: "",
      seriesNumber: "",
      publisher: "",
      date: "",
      isbn: "",
      annotation: "",
      keywords: "",
    },
    reportPath: "C:\\Library\\report.md",
  });
  await page.goto("/");

  await page.locator(".bl-row").first().click();
  await expect(page.locator(".rules-count")).toHaveText("2 / 3");
  await expect(page.getByRole("button", { name: "Сбросить к стандартным" })).toBeVisible();

  await page.getByRole("button", { name: "Отчёт…" }).click();
  await expect(page.getByText("Отчёт сохранён: C:\\Library\\report.md", { exact: true })).toBeVisible();
  expect(await callsOf(page, "ExportReport")).toHaveLength(1);

  await page.getByRole("button", { name: "Сбросить к стандартным" }).click();
  await expect(page.locator(".rules-count")).toHaveText("3 / 3");
  await expect(page.getByRole("button", { name: "Сбросить к стандартным" })).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "Правило: Кавычки-ёлочки «…»" })).toBeChecked();
  expect(await callsOf(page, "ResetRuleSet")).toHaveLength(1);
});
