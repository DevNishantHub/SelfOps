import ExcelJS from "exceljs";

const collections = {
  accounts: "Accounts",
  income: "Income",
  expenses: "Expenses",
  holdings: "Holdings",
  investments: "Buys and sells",
  savings: "Savings",
  transfers: "Transfers",
  budgets: "Budgets",
  recurring: "Recurring rules",
  categories: "Categories",
  "income-sources": "Income sources",
};

export async function buildWorkbook(api) {
  const book = new ExcelJS.Workbook();
  for (const [resource, name] of Object.entries(collections)) {
    const sheet = book.addWorksheet(name, { views: [{ state: "frozen", ySplit: 1 }] });
    const records = [];
    let total;
    do {
      const page = await api.paged(resource + "?limit=200&offset=" + records.length);
      total = page.total;
      if (!page.items.length && records.length < total) {
        throw Error("The records changed during export. Please try again.");
      }
      records.push(...page.items);
    } while (records.length < total);
    const keys = [...new Set(records.flatMap(Object.keys))];
    sheet.columns = keys.map((key) => ({
      key,
      header: key.replace(/_minor$/, " (INR)").replaceAll("_", " "),
      width: Math.max(18, key.length + 3),
    }));
    for (const record of records) {
      sheet.addRow(
        keys.map((key) => {
          const value = record[key];
          if (value == null) return null;
          if (key.endsWith("_minor")) return value / 100;
          return typeof value === "object" ? JSON.stringify(value) : value;
        }),
      );
    }
    if (keys.length) {
      sheet.getRow(1).font = { bold: true };
      sheet.autoFilter = { from: "A1", to: { row: 1, column: keys.length } };
    }
  }
  return book.xlsx.writeBuffer();
}
