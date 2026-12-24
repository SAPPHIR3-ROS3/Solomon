import type { ToolTable } from "./toolData";

export function ToolTableView({ table }: { table: ToolTable }) {
  const numeric = table.columns.map((_, column) => table.rows.some((row) => row[column]) && table.rows.every((row) => !row[column] || /^-?\d+(\.\d+)?$/.test(row[column])));
  return (
    <div className="chat-tool-table">
      {table.rows.length ? (
        <div className="chat-tool-table-scroll" tabIndex={0}>
          <table>
            <thead><tr>{table.columns.map((column, index) => <th className={numeric[index] ? "is-number" : undefined} key={index} scope="col">{column}</th>)}</tr></thead>
            <tbody>{table.rows.map((row, index) => (
              <tr key={index}>{row.map((cell, column) => <td className={numeric[column] ? "is-number" : undefined} key={column}>{cell}</td>)}</tr>
            ))}</tbody>
          </table>
        </div>
      ) : <p>No rows.</p>}
      {table.note ? <p>{table.note}</p> : null}
    </div>
  );
}
