const UNAVAILABLE_MESSAGES: Record<string, string> = {
    PRODUCT_UNAVAILABLE: 'This product is currently unavailable.',
    TOPPING_UNAVAILABLE: 'One or more selected toppings are currently unavailable.',
    OPTION_UNAVAILABLE: 'One or more selected options are currently unavailable.',
};

export function unavailableMessage(reason?: string | null): string {
    if (reason && UNAVAILABLE_MESSAGES[reason]) return UNAVAILABLE_MESSAGES[reason];
    return 'This item is currently unavailable.';
}
