// The mail editor sets the saved HTML when it loads and reports it back rewritten (for example with
// class="text-node"). That first report stands for the saved template, so whenever the editor reports
// it again, the saved HTML is kept and the settings do not count it as a change.
export const createMailContentMapper = (saved: string) => {
  let loaded: string | undefined
  return (value: string): string => {
    // An empty template is not set on load, so the first report is then a real edit
    if (loaded === undefined && saved) loaded = value
    return value === loaded ? saved : value
  }
}
