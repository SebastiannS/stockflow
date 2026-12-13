interface TableSkeletonRowsProps {
  columns: number;
}

export function TableSkeletonRows({ columns }: TableSkeletonRowsProps) {
  return Array.from({ length: 5 }, (_, row) => (
    <tr key={row} className="table-skeleton-row" aria-hidden="true">
      {Array.from({ length: columns }, (_, column) => (
        <td key={column}>
          <span className="table-skeleton-bar" />
        </td>
      ))}
    </tr>
  ));
}
