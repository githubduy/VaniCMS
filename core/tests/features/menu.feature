@core @menu
Feature: Header and footer menus

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner adds links and visitors see them in the header
    When the owner saves the page "Giới thiệu" as "published" with the blocks:
      | type      | level | text                    |
      | paragraph |       | Chúng tôi bán gạo sạch. |
    And the owner adds the menu item "Giới thiệu" to the "header" menu linking to the page "Giới thiệu"
    And the owner adds the menu item "Báo giá" to the "header" menu linking to the address "/bao-gia"
    Then a visitor sees the menu link "Giới thiệu" to "/gioi-thieu" on "/"
    And a visitor sees the menu link "Báo giá" to "/bao-gia" on "/"

  Scenario: An entry can be nested under the entry above it
    When the owner adds the menu item "Mục cha" to the "header" menu linking to the address "/cha"
    And the owner adds the menu item "Mục con" to the "header" menu linking to the address "/con"
    And the owner nests the menu item "Mục con" in
    Then a visitor sees "Mục con" nested under "Mục cha" on "/"

  Scenario: Entries under an entry are shown nested under it when added there
    When the owner adds the menu item "Giới thiệu" to the "header" menu linking to the address "/gioi-thieu"
    And the owner adds the menu item "Đội ngũ" to the "header" menu under "Giới thiệu" linking to the address "/doi-ngu"
    Then a visitor sees "Đội ngũ" nested under "Giới thiệu" on "/"

  Scenario: Entries can be moved up and down and visitors see the new order
    When the owner adds the menu item "Mục một" to the "header" menu linking to the address "/mot"
    And the owner adds the menu item "Mục hai" to the "header" menu linking to the address "/hai"
    And the owner adds the menu item "Mục ba" to the "header" menu linking to the address "/ba"
    And the owner moves the menu item "Mục ba" up
    And the owner moves the menu item "Mục ba" up
    Then a visitor sees "Mục ba" before "Mục một" on "/"
    And a visitor sees "Mục một" before "Mục hai" on "/"

  Scenario: The order from drag and drop is saved, with nesting
    When the owner adds the menu item "Mục một" to the "header" menu linking to the address "/mot"
    And the owner adds the menu item "Mục hai" to the "header" menu linking to the address "/hai"
    And the owner adds the menu item "Mục ba" to the "header" menu linking to the address "/ba"
    And the owner saves the order of the "header" menu as:
      | label   | parent   |
      | Mục ba  |          |
      | Mục một | Mục ba   |
      | Mục hai |          |
      | Shop     |          |
      | About us |          |
      | Contact  |          |
    Then a visitor sees "Mục một" nested under "Mục ba" on "/"
    And a visitor sees "Mục ba" before "Mục hai" on "/"

  Scenario: An entry can be moved out of the entry above it
    When the owner adds the menu item "Mục cha" to the "header" menu linking to the address "/cha"
    And the owner adds the menu item "Mục con" to the "header" menu under "Mục cha" linking to the address "/con"
    And the owner moves the menu item "Mục con" out
    Then a visitor sees "Mục cha" before "Mục con" on "/"

  Scenario: Deleting an entry also deletes the entries below it
    When the owner adds the menu item "Mục cha" to the "header" menu linking to the address "/cha"
    And the owner adds the menu item "Mục con" to the "header" menu under "Mục cha" linking to the address "/con"
    And the owner deletes the menu item "Mục cha"
    Then a visitor does not see the menu link "Mục con" on "/"

  Scenario: A menu cannot link to a draft page, and an unsafe address is refused
    When the owner saves the page "Bản nháp" as "draft" with the blocks:
      | type      | level | text           |
      | paragraph |       | Chưa xong đâu. |
    And the owner tries to add the menu item "Nháp" to the "header" menu linking to the page "Bản nháp"
    Then the response status is 422
    And the editor shows "Choose a published page"
    And the owner tries to add the menu item "Xấu" to the "header" menu linking to the address "javascript:alert(1)"
    And the response status is 422
    And the editor shows "Enter an address that starts with https://"

  Scenario: A menu entry disappears when its page is taken back to draft
    When the owner saves the page "Khuyến mãi" as "published" with the blocks:
      | type      | level | text              |
      | paragraph |       | Giảm giá hôm nay. |
    And the owner adds the menu item "Khuyến mãi" to the "header" menu linking to the page "Khuyến mãi"
    Then a visitor sees the menu link "Khuyến mãi" to "/khuyen-mai" on "/"
    And the owner saves the changes to the page "Khuyến mãi" with title "Khuyến mãi" and status "draft" with the blocks:
      | type      | level | text              |
      | paragraph |       | Giảm giá hôm nay. |
    Then a visitor does not see the menu link "Khuyến mãi" on "/"

  Scenario: Footer links appear in the footer
    When the owner adds the menu item "Liên hệ" to the "footer" menu linking to the address "/lien-he"
    Then a visitor sees "Liên hệ" in the footer on "/"

  Scenario: A menu has at most three levels
    When the owner adds the menu item "Cấp một" to the "header" menu linking to the address "/mot"
    And the owner adds the menu item "Cấp hai" to the "header" menu under "Cấp một" linking to the address "/hai"
    And the owner adds the menu item "Cấp ba" to the "header" menu under "Cấp hai" linking to the address "/ba"
    And the owner tries to add the menu item "Cấp bốn" to the "header" menu under "Cấp ba" linking to the address "/bon"
    Then the response status is 422
    And the editor shows "A menu has at most three levels."

  Scenario: An editor manages the menus and cannot open the settings
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    And the editor adds the menu item "Tin tức" to the "header" menu linking to the address "/tin-tuc"
    Then a visitor sees the menu link "Tin tức" to "/tin-tuc" on "/"
    And the editor opens "/admin/menus" and gets 200
    And the editor opens "/admin/appearance" and gets 403

  Scenario: The menus page lists both menus and serves the drag and drop script
    When the owner adds the menu item "Mục đầu" to the "header" menu linking to the address "/dau"
    And the owner adds the menu item "Mục cuối" to the "footer" menu linking to the address "/cuoi"
    Then GET "/admin/menus" returns 200 containing "Mục đầu"
    And GET "/admin/menus" returns 200 containing "Mục cuối"
    And GET "/assets/menu.js" returns 200 containing "menu-list"
    And GET "/assets/vendor/sortable-1.15.6.min.js" returns 200 containing "Sortable"
