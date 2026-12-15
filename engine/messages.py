"""The language of the messages the engine sends back to the app."""

_LANGUAGE = "en"


def set_language(value):
    global _LANGUAGE
    _LANGUAGE = "tr" if value == "tr" else "en"


def msg(english, turkish):
    """Gives the text in the language chosen in the app."""
    return turkish if _LANGUAGE == "tr" else english
