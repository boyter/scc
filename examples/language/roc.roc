# A small Roc program exercising comments and strings.
# Roc has no multi-line comment syntax, so each line uses #.

## Formats a greeting for the given planet.
greeting = |planet|
    if planet == "Earth" {
        "Hello, ${planet}!"
    } else {
        "Hello, ${planet}!" # a trailing comment after code
    }

# A string may contain a # without starting a comment.
hash_note = "The # character starts a comment in Roc"

# A single-quoted grapheme ('a' below) is a character literal.
first_char = 'a'

# A triple-quoted string spans multiple lines.
poem =
    """
    Roses are red,
    Violets are blue,
    ${hash_note}
    """

describe = |value|
    when value is
        0 -> "zero"
        _ -> "other"

main =
    greeting_text = greeting("Venus")

    if Str.is_empty(greeting_text) || greeting_text == "" {
        "empty"
    } else if describe(0) != "zero" && first_char == 'a' {
        "unexpected"
    } else {
        greeting_text
    }
