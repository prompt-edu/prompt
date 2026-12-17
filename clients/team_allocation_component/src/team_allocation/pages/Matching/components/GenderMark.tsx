const GENDER_SYMBOLS: Record<string, string> = { female: '♀', male: '♂', diverse: '⚧' }

export const GenderMark = ({ gender }: { gender: string | null }) =>
  gender && GENDER_SYMBOLS[gender] ? (
    <span className='mr-1 text-muted-foreground' title={gender} role='img' aria-label={gender}>
      {GENDER_SYMBOLS[gender]}
    </span>
  ) : null
