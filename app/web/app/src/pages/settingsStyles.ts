const row = 'relative flex items-center justify-between px-4 py-[11px] type-title-3 hairline-[16px]';
const integration = 'relative grid items-center gap-x-3 px-4 py-[11px] type-title-3 hairline-[52px]';
const field = 'w-[220px] flex-none rounded-[8px] border-0 bg-quaternary px-2.5 py-[5px] type-body text-primary';

export const settingsUi = {
  centered: 'mx-auto max-w-[calc(640px+2*var(--body-gutter))]',
  body: 'mx-(--body-gutter) mt-5 mb-[120px] max-w-[640px]',
  group: 'overflow-hidden rounded-[10px] bg-quinary',
  sectionHeader: 'mx-4 mt-7 mb-2 type-subhead-emphasized uppercase text-secondary',
  footer: 'mx-4 mt-2 type-callout text-secondary',

  row,
  controlRow: `${row} cursor-pointer gap-4`,
  rowText: 'flex flex-col gap-0.5',
  rowDetail: 'type-callout text-secondary',
  value: 'inline-flex items-center gap-1.5 text-right type-body-reduced text-secondary',
  dot: 'size-2 rounded-full bg-green',

  download:
    'relative grid grid-cols-[28px_minmax(0,1fr)_auto] items-center gap-x-4 px-4 py-[11px] hover:bg-quinary hairline-[60px]',
  updateDot: 'size-2.5 justify-self-center rounded-full bg-key',
  downloadText: 'flex min-w-0 flex-col gap-0.5',
  downloadTitle: 'type-title-3-emphasized text-key',
  downloadDetail: 'type-body text-secondary',
  chevron: 'text-tertiary',
  guideTab:
    'rounded-[12px] bg-quaternary px-3 py-1 type-callout-emphasized text-secondary hover:text-primary aria-pressed:bg-key-bg aria-pressed:text-white',
  steps: 'mx-4 mt-2.5 list-decimal ps-[18px] type-body-tall text-secondary [&>li+li]:mt-1',

  integration: `${integration} grid-cols-[24px_minmax(0,1fr)_auto]`,
  integrationPlain: `${integration} grid-cols-[minmax(0,1fr)_auto]`,
  integrationIcon: 'grid size-6 place-items-center rounded-[6px] bg-quaternary text-primary',
  integrationName: 'min-w-0',
  linkRow: 'w-full cursor-pointer text-start hover:bg-quaternary',
  inlineButton: 'ml-2 rounded-[12px] bg-quaternary px-2.5 py-[3px] type-callout-emphasized text-primary disabled:opacity-50',
  inlineLink: 'text-key',
  layoutBar: 'my-3 flex flex-wrap items-center justify-between gap-2 rounded-[10px] bg-quinary px-3 py-2 type-callout text-secondary',
  layoutReset: 'inline-flex items-center gap-1.5 rounded-[8px] bg-quaternary px-2.5 py-1.5 type-callout-emphasized text-primary hover:bg-tertiary',
  layoutDropZone: 'outline outline-1 outline-dashed outline-key/30',
  layoutItem: 'grid grid-cols-[28px_minmax(0,1fr)] lg:grid-cols-[28px_minmax(0,1fr)_auto] items-center gap-2 border-b border-white/5 last:border-b-0',
  layoutHandle: 'rounded-[7px] px-2 py-1.5 text-[10px] text-secondary hover:bg-quaternary hover:text-primary cursor-grab active:cursor-grabbing',
  layoutActions: 'col-span-2 flex flex-wrap items-center justify-start gap-1 py-1 lg:col-span-1 lg:justify-end',
  layoutMoveSelect: 'max-w-36 rounded-[7px] bg-quaternary px-2 py-1.5 text-[10px] text-primary',
  layoutNudge: 'rounded-[7px] px-2 py-1.5 text-[10px] text-secondary hover:bg-quaternary hover:text-primary disabled:opacity-35',
  layoutRemove: 'rounded-[7px] px-2 py-1.5 text-[10px] text-secondary hover:bg-red-500/15 hover:text-red-300',
  layoutRestore: 'rounded-[7px] px-2 py-1 text-[11px] text-primary underline underline-offset-2 hover:bg-quaternary',

  switch: [
    'relative h-[22px] w-[38px] flex-none cursor-pointer appearance-none rounded-[11px] bg-quaternary transition-[background-color] duration-200 checked:bg-green',
    'after:absolute after:top-0.5 after:left-0.5 after:size-[18px] after:rounded-full after:bg-white after:shadow-[0_1px_3px_rgb(0_0_0/0.3)] after:transition-[translate] after:duration-200 checked:after:translate-x-4',
  ].join(' '),
  input: field,
};
