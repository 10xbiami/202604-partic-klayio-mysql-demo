export default function Table({ columns, rows, onRowClick }) {
  return (
    <table className="data-table">
      <thead>
        <tr>
          {columns.map(column => <th key={column.key}>{column.label}</th>)}
        </tr>
      </thead>
      <tbody>
        {rows.map(row => (
          <tr key={row.id || row.run_id} onClick={onRowClick ? () => onRowClick(row) : undefined} className={onRowClick ? 'clickable' : ''}>
            {columns.map(column => (
              <td key={column.key}>{column.render ? column.render(row[column.key], row) : row[column.key]}</td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  )
}
