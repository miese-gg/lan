<script lang="ts">
  import MarkdownPreview from "./MarkdownPreview.svelte";

  interface Props {
    label: string;
    /** What belongs into this field, and what doesn't. */
    help: string;
    value: string;
    maxlength: number;
    placeholder?: string;
  }
  let { label, help, value = $bindable(), maxlength, placeholder }: Props = $props();

  const id = $props.id();
  // "required" alone would accept spaces.
  const blank = $derived(value !== "" && value.trim() === "");
</script>

<label>
  {label} <span class="quiet">Markdown</span>
  <textarea
    bind:value
    rows="6"
    required
    {maxlength}
    {placeholder}
    aria-describedby={id}
    {@attach (field: HTMLTextAreaElement) => field.setCustomValidity(blank ? "Please write something here." : "")}
  ></textarea>
</label>
<p class="quiet" {id}>{help}</p>
<MarkdownPreview text={value} />
