import type { DragEvent, ReactNode } from 'react';
import { useUi } from '@/state/ui';

export interface ArrangeableBlock {
  id: string;
  label: string;
  content: ReactNode;
}

export function ArrangeLayout({ group, items }: { group: string; items: ArrangeableBlock[] }) {
  const editMode = useUi((state) => state.layoutEditMode);
  const layout = useUi((state) => state.contentLayouts[group] ?? { order: [], hidden: [] });
  const move = useUi((state) => state.moveContentBlock);
  const hide = useUi((state) => state.hideContentBlock);
  const restore = useUi((state) => state.restoreContentBlock);
  const reset = useUi((state) => state.resetContentLayout);

  const index = new Map(layout.order.map((id, position) => [id, position]));
  const sorted = items
    .map((item, defaultIndex) => ({ item, defaultIndex }))
    .sort((a, b) => (index.get(a.item.id) ?? Number.MAX_SAFE_INTEGER - items.length + a.defaultIndex) -
      (index.get(b.item.id) ?? Number.MAX_SAFE_INTEGER - items.length + b.defaultIndex))
    .map(({ item }) => item)
    .filter((item) => !layout.hidden.includes(item.id));

  function drop(event: DragEvent<HTMLElement>, beforeId?: string) {
    event.preventDefault();
    event.stopPropagation();
    const id = event.dataTransfer.getData('application/x-daze-content');
    if (id) move(group, id, beforeId);
  }

  if (!editMode) return <>{sorted.map((item) => <div key={item.id} className="contents">{item.content}</div>)}</>;

  return (
    <div className="contents" onDragOver={(event) => event.preventDefault()} onDrop={(event) => drop(event)}>
      {sorted.map((item, itemIndex) => (
        <div
          key={item.id}
          className="relative grid grid-cols-[auto_minmax(0,1fr)] items-start gap-1 rounded-[12px] border border-dashed border-key/35 bg-key/5 px-1 py-1 lg:grid-cols-[auto_minmax(0,1fr)_auto]"
          onDragOver={(event) => event.preventDefault()}
          onDrop={(event) => drop(event, item.id)}
        >
          <button
            type="button"
            className="sticky top-3 mt-2 cursor-grab rounded-[8px] bg-quaternary px-2 py-1.5 text-[10px] font-semibold text-primary active:cursor-grabbing"
            draggable
            aria-label={`Move ${item.label}`}
            title={`Drag ${item.label} to reorder`}
            onDragStart={(event) => {
              event.dataTransfer.effectAllowed = 'move';
              event.dataTransfer.setData('application/x-daze-content', item.id);
            }}
          >
            Drag
          </button>
          <div className="min-w-0">{item.content}</div>
          <div className="sticky top-3 col-span-2 mt-2 flex flex-wrap justify-start gap-1 lg:col-span-1 lg:justify-end">
            <button type="button" className="rounded-[8px] px-2 py-1.5 text-[10px] text-secondary hover:bg-quaternary disabled:opacity-35" aria-label={`Move ${item.label} up`} disabled={itemIndex === 0} onClick={() => move(group, item.id, sorted[itemIndex - 1]?.id)}>Up</button>
            <button type="button" className="rounded-[8px] px-2 py-1.5 text-[10px] text-secondary hover:bg-quaternary disabled:opacity-35" aria-label={`Move ${item.label} down`} disabled={itemIndex === sorted.length - 1} onClick={() => move(group, item.id, sorted[itemIndex + 2]?.id)}>Down</button>
            <button
              type="button"
              className="rounded-[8px] px-2 py-1.5 text-[10px] text-secondary hover:bg-red-500/15 hover:text-red-300"
              aria-label={`Remove ${item.label} from this layout`}
              title={`Remove ${item.label} from this layout`}
              onClick={() => hide(group, item.id)}
            >
              Remove
            </button>
          </div>
        </div>
      ))}
      <div
        className="my-2 rounded-[8px] border border-dashed border-key/30 px-3 py-2 text-[11px] text-secondary"
        onDragOver={(event) => event.preventDefault()}
        onDrop={(event) => drop(event)}
      >
        Drop at the end
        {(layout.hidden.length > 0 || layout.order.length > 0) && (
          <button type="button" className="ml-3 text-primary underline" onClick={() => reset(group)}>
            Restore this page
          </button>
        )}
      </div>
      {layout.hidden.length > 0 && (
        <div className="my-2 flex flex-wrap items-center gap-2 rounded-[8px] border border-dashed border-key/30 px-3 py-2 text-[11px] text-secondary">
          <span>Removed from this layout:</span>
          {items.filter((item) => layout.hidden.includes(item.id)).map((item) => (
            <button key={item.id} type="button" className="text-primary underline underline-offset-2" onClick={() => restore(group, item.id)}>
              Restore {item.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
