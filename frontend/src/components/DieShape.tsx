const SHAPES: Record<number, { outer: string; facets?: string }> = {
  4: { outer: "50,7 95,88 5,88", facets: "50,7 50,62 M5,88 50,62 95,88" },
  6: { outer: "12,12 88,12 88,88 12,88" },
  8: { outer: "50,4 95,50 50,96 5,50", facets: "5,50 95,50" },
  10: { outer: "50,4 94,44 50,96 6,44", facets: "6,44 50,62 94,44 M50,62 50,96" },
  12: { outer: "50,4 95,37 78,93 22,93 5,37", facets: "50,22 78,42 67,75 33,75 22,42 50,22" },
  20: { outer: "50,3 93,27 93,73 50,97 7,73 7,27", facets: "50,22 79,70 21,70 50,22 M50,3 50,22 M93,27 79,70 M7,27 21,70 M50,97 79,70 M50,97 21,70" },
};

function facetPath(f: string): string {
  return f
    .split("M")
    .map((seg) => "M" + seg.trim().split(/\s+/).join(" L"))
    .join(" ");
}

interface Props {
  sides: number;
  className?: string;
  strokeWidth?: number;
}

export function DieShape({ sides, className = "", strokeWidth = 4 }: Props) {
  const shape = SHAPES[sides];
  return (
    <svg viewBox="0 0 100 100" className={className} aria-hidden="true">
      {shape ? (
        <>
          <polygon
            points={shape.outer}
            fill="currentColor"
            fillOpacity={0.14}
            stroke="currentColor"
            strokeWidth={strokeWidth}
            strokeLinejoin="round"
          />
          {shape.facets && (
            <path
              d={facetPath(shape.facets)}
              fill="none"
              stroke="currentColor"
              strokeOpacity={0.35}
              strokeWidth={strokeWidth * 0.6}
              strokeLinejoin="round"
            />
          )}
        </>
      ) : (
        <>
          <circle cx="50" cy="50" r="44" fill="currentColor" fillOpacity={0.14} stroke="currentColor" strokeWidth={strokeWidth} />
          <ellipse cx="50" cy="50" rx="44" ry="16" fill="none" stroke="currentColor" strokeOpacity={0.35} strokeWidth={strokeWidth * 0.6} />
        </>
      )}
    </svg>
  );
}
