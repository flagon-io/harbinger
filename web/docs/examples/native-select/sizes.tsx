import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

export default function NativeSelectSizes() {
  return (
    <div className="flex flex-wrap items-center gap-3">
      {(["sm", "default"] as const).map((size) => (
        <NativeSelect key={size} size={size} aria-label={`Rows per page (${size})`} defaultValue="25" className="w-28">
          <NativeSelectOption value="25">25 rows</NativeSelectOption>
          <NativeSelectOption value="50">50 rows</NativeSelectOption>
          <NativeSelectOption value="100">100 rows</NativeSelectOption>
        </NativeSelect>
      ))}
    </div>
  );
}
