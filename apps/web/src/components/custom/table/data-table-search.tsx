import { Input } from "@pengi/ui";
import * as React from "react";

interface DataTableSearchProps {
	/** The search in effect, owned by the parent. */
	value: string;
	/** Called once the user pauses, never with the value already in effect. */
	onChange: (value: string) => void;
	delay: number;
	placeholder: string;
}

/**
 * The table's search box. It holds the text being typed, so a key press renders
 * this input and not the rows; the parent hears about it after `delay`. This is
 * the only debounce: screens must not add another one.
 */
export function DataTableSearch({
	value,
	onChange,
	delay,
	placeholder,
}: DataTableSearchProps) {
	const [text, setText] = React.useState(value);
	const [seenValue, setSeenValue] = React.useState(value);
	const [sent, setSent] = React.useState<string | null>(null);

	// A new `value` is either our own search coming back, and then the user may
	// have typed further, or a change made elsewhere, which replaces the text.
	if (value !== seenValue) {
		setSeenValue(value);
		setSent(null);
		if (value !== sent) setText(value);
	}

	const onChangeRef = React.useRef(onChange);
	React.useEffect(() => {
		onChangeRef.current = onChange;
	});

	// Runs during IME composition too: Android keyboards compose every word, so
	// waiting for the end of it would hold the search back.
	React.useEffect(() => {
		if (text === value) return;
		const timer = setTimeout(() => {
			setSent(text);
			onChangeRef.current(text);
		}, delay);
		return () => clearTimeout(timer);
	}, [text, value, delay]);

	return (
		<Input
			placeholder={placeholder}
			value={text}
			onChange={(event) => setText(event.target.value)}
			className="max-w-sm w-full"
		/>
	);
}
