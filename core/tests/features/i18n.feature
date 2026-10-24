@core @i18n
Feature: Interface languages (English and Vietnamese)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: English is the default
    Then GET "/login" returns 200 containing "Log in"

  Scenario: A visitor switches the language to Vietnamese
    When the visitor switches the language to "vi" from "/login"
    Then GET "/login" returns 200 containing "Đăng nhập"
    And GET "/login" returns 200 containing "lang=\"vi\""

  Scenario: An unknown language is ignored
    When the visitor switches the language to "xx" from "/login"
    Then GET "/login" returns 200 containing "Log in"

  Scenario: The owner sets the site language to Vietnamese
    When the owner sets the site language to "vi"
    Then a visitor sees "/login" with status 200 containing "Đăng nhập"
    And a visitor sees "/shop" with status 503 containing "Sắp ra mắt"

  Scenario: The shop menu follows the visitor's language
    When the visitor switches the language to "vi" from "/shop"
    Then GET "/shop" returns 200 containing "Cửa hàng"
    And GET "/admin" returns 200 containing "Có ít nhất một sản phẩm đã đăng"

  Scenario: The shop pages read in Vietnamese
    Given the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    When the visitor switches the language to "vi" from "/shop"
    Then GET "/shop/t-shirt" returns 200 containing "Thêm vào giỏ"
    And GET "/shop/cart" returns 200 containing "Giỏ hàng"

  Scenario: The shop admin pages read in Vietnamese
    When the visitor switches the language to "vi" from "/admin"
    Then GET "/admin/shop/products" returns 200 containing "Thêm sản phẩm"
    And GET "/admin/shop/settings" returns 200 containing "Cài đặt cửa hàng"

  Scenario: The language switch after a failed form goes back to a page that opens with GET
    When the owner tries to publish the store
    Then the response status is 422
    And the page links the language switch back to "/admin"
