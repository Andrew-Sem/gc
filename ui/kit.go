package ui

// Class strings for native controls, ported from shadcn/ui. Controls stay native elements so
// htmx attributes and form fields work as they are; these only give them the look.

type ButtonVariant string

const (
	Primary     ButtonVariant = "bg-primary text-primary-foreground hover:bg-primary/90"
	Secondary   ButtonVariant = "bg-secondary text-secondary-foreground hover:bg-secondary/80"
	Outline     ButtonVariant = "border border-input bg-card hover:bg-accent hover:text-accent-foreground dark:bg-background/50 dark:border-input dark:hover:bg-input/50"
	Ghost       ButtonVariant = "hover:bg-accent hover:text-accent-foreground dark:hover:bg-accent/50"
	Destructive ButtonVariant = "text-destructive hover:bg-destructive/10 dark:hover:bg-destructive/20"
)

type ButtonSize string

const (
	Regular ButtonSize = "h-11 sm:h-10 px-4 py-2 has-[>svg]:px-3"
	Small   ButtonSize = "h-9 gap-1.5 px-3 has-[>svg]:px-2.5"
	// IconSize is a square button that holds only an icon.
	IconSize ButtonSize = "size-10"
)

const buttonBase = "inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 whitespace-nowrap rounded-md text-sm font-medium transition-colors outline-none " +
	"focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 " +
	"disabled:pointer-events-none not-data-loading:disabled:opacity-50 " +
	"[&.htmx-request]:pointer-events-none not-data-loading:[&.htmx-request]:opacity-60 [.htmx-request_&]:pointer-events-none not-data-loading:[.htmx-request_&]:opacity-60"

// Button is the class of a <button> or of a link that looks like one.
func Button(variant ButtonVariant, size ButtonSize) string {
	return buttonBase + " " + string(variant) + " " + string(size)
}

const (
	inputBase = "h-11 sm:h-10 min-w-0 rounded-md border border-input bg-transparent px-3 py-1 text-base shadow-xs transition-[color,box-shadow] outline-none md:text-sm " +
		"placeholder:text-muted-foreground dark:bg-background/50 " +
		"focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 " +
		"aria-invalid:border-destructive aria-invalid:ring-destructive/20"

	// Input fills its row; NumberInput sits inside a sentence like "Every [1] hours".
	Input       = inputBase + " w-full"
	Select      = inputBase + " w-full cursor-pointer appearance-none pr-9 [&>option]:bg-card [&>option]:text-foreground"
	Textarea    = "min-h-28 w-full min-w-0 resize-y rounded-md border border-input bg-transparent px-3 py-2 font-mono text-base shadow-xs transition-[color,box-shadow] outline-none placeholder:font-sans placeholder:text-base placeholder:text-muted-foreground md:text-xs md:placeholder:text-sm dark:bg-background/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-invalid:border-destructive aria-invalid:ring-destructive/20"
	NumberInput = inputBase + " w-16 text-center"

	// Switch is a checkbox drawn as an on/off switch, for a setting row.
	Switch = "relative h-[18px] w-8 shrink-0 cursor-pointer appearance-none rounded-full bg-input transition-colors outline-none " +
		"checked:bg-primary focus-visible:ring-[3px] focus-visible:ring-ring/50 " +
		"before:absolute before:top-0.5 before:left-0.5 before:size-3.5 before:rounded-full before:bg-white dark:before:bg-background before:shadow-sm before:transition-transform checked:before:translate-x-3.5"

	Label = "flex items-center gap-2 text-sm leading-none font-medium select-none"

	Link = "font-medium underline underline-offset-4 hover:text-primary"

	Table     = "w-full caption-bottom text-sm"
	TableHead = "h-11 px-4 bg-muted/60 text-left align-middle font-medium whitespace-nowrap text-muted-foreground"
	TableRow  = "border-b transition-colors last:border-0 hover:bg-muted/50"
	TableCell = "lg:px-4 lg:py-3.5 align-middle"
)

type BadgeVariant string

const (
	Neutral  BadgeVariant = "bg-secondary text-secondary-foreground"
	Positive BadgeVariant = "bg-success/10 text-success"
	Negative BadgeVariant = "bg-destructive/10 text-destructive"
	Muted    BadgeVariant = "border text-muted-foreground"
)

func Badge(variant BadgeVariant) string {
	return "inline-flex w-fit shrink-0 items-center gap-1 rounded-md px-2 py-0.5 text-xs font-semibold whitespace-nowrap " + string(variant)
}
